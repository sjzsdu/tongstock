package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/sjzsdu/tongstock/pkg/signalstate"
	"github.com/sjzsdu/tongstock/pkg/statesnapshot"
)

func (s *Server) handleScreenOptions(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"dimensions": signalstate.Metadata()})
}
func (s *Server) handleScreen(c *gin.Context) {
	// codes=all 表示全市场股票池：由服务端读取本地股票基础信息，
	// 避免前端把数千个代码塞进查询串（易触发代理的 414/431 限制）。
	allCodes := strings.TrimSpace(c.Query("codes")) == "all"
	codes := normalizeCodeList(strings.Split(c.Query("codes"), ","))
	if !allCodes && len(codes) == 0 {
		code, message := statusError(http.StatusBadRequest)
		WriteError(c, http.StatusBadRequest, code, message)
		return
	}
	_, legacySignals := c.Request.URL.Query()["signals"]
	if legacySignals || c.DefaultQuery("type", "day") != "day" {
		WriteError(c, 400, "validation_failed", "需要 codes；状态筛选仅支持日线，请用 state_filter 替代 signals")
		return
	}
	date, err := normalizeStateDate(c.Query("date"))
	if err != nil {
		WriteError(c, 400, "validation_failed", err.Error())
		return
	}
	var filter statesnapshot.StateFilter
	if raw := c.Query("state_filter"); raw != "" {
		if strings.TrimSpace(raw) == "null" {
			WriteError(c, 400, "validation_failed", "state_filter 必须是合法条件对象")
			return
		}
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.DisallowUnknownFields()
		err = dec.Decode(&filter)
		if err == nil {
			var extra any
			if dec.Decode(&extra) != io.EOF {
				err = io.ErrUnexpectedEOF
			}
		}
		if err != nil {
			WriteError(c, 400, "validation_failed", "state_filter 必须是合法条件对象")
			return
		}
	}
	if err = filter.Validate(); err != nil {
		WriteError(c, 400, "validation_failed", err.Error())
		return
	}
	if s.storage == nil {
		WriteError(c, 503, "service_unavailable", "数据服务正在准备中，请稍后重试")
		return
	}
	if allCodes {
		if s.stockinfoDB == nil {
			WriteError(c, 503, "service_unavailable", "股票基础信息未就绪")
			return
		}
		infos, err := s.stockinfoDB.GetAll()
		if err != nil {
			WriteError(c, 500, "storage_error", "读取股票基础信息失败")
			return
		}
		codes = make([]string, 0, len(infos))
		for _, info := range infos {
			codes = append(codes, info.Code)
		}
		if len(codes) == 0 {
			WriteError(c, 503, "service_unavailable", "股票基础信息为空，请先同步股票列表")
			return
		}
	}
	out, err := (statesnapshot.Store{DB: s.storage.DB()}).Screen(c.Request.Context(), codes, strings.ReplaceAll(date, "-", ""), filter)
	if err != nil {
		WriteError(c, 500, "storage_error", "读取每日状态失败，请稍后重试")
		return
	}
	results := make([]gin.H, 0, len(out.Results))
	for _, r := range out.Results {
		results = append(results, gin.H{"code": r.Code, "name": r.Name, "date": r.Date, "states": r.States, "last": gin.H{"Close": r.Close, "PrevClose": r.PrevClose}, "transition_date": r.TransitionDate})
	}
	c.JSON(http.StatusOK, gin.H{"date": out.Date, "dimensions": signalstate.Metadata(), "results": results, "total": len(codes), "successCount": len(results), "insufficientCount": out.InsufficientCount, "missingCount": out.MissingCount, "coverage": out.Coverage})
}
