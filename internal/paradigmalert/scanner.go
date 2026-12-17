// Package paradigmalert is the paradigm-condition scanner that used to live
// behind pkg/server's /api/paradigms/alerts route. WAN-418 removed the HTTP
// transport, so the evaluation logic lives here as a transport-free domain
// service; the cache is now consumed by native UI views instead of a handler.
package paradigmalert

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sjzsdu/tongstock/internal/paradigms"
	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// Alert is one met paradigm condition for one stock.
type Alert struct {
	ParadigmID string `json:"paradigm_id"`
	StockCode  string `json:"stock_code"`
	StockName  string `json:"stock_name,omitempty"`
	Side       string `json:"side"`
	Type       string `json:"type"`
	Condition  string `json:"condition"`
	Status     string `json:"status"`
	Value      string `json:"value,omitempty"`
	Severity   string `json:"severity"`
}

// KlineFetcher supplies historical daily bars for condition evaluation.
// *tdx.Service implements it; tests can supply a fixed kline set.
type KlineFetcher interface {
	FetchKlineAll(code string, ktype uint8) ([]*protocol.Kline, error)
}

// EvaluatedCondition is one condition evaluated against current stock data.
type EvaluatedCondition struct {
	Condition string `json:"condition"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Value     string `json:"value,omitempty"`
}

// Scanner periodically evaluates all stored paradigms and keeps the latest
// alerts in memory for UI reads.
type Scanner struct {
	fetcher  KlineFetcher
	store    *paradigms.Store
	mu       sync.RWMutex
	cache    []Alert
	lastScan time.Time
}

func New(fetcher KlineFetcher, store *paradigms.Store) *Scanner {
	return &Scanner{fetcher: fetcher, store: store}
}

// Scan runs one full pass. It is intended to be registered on the core
// TaskRunner; it never panics on a single bad paradigm.
func (s *Scanner) Scan(_ context.Context) {
	alerts := s.collect("")
	s.mu.Lock()
	s.cache = alerts
	s.lastScan = time.Now()
	s.mu.Unlock()
}

// Alerts returns the last scan result and its timestamp.
func (s *Scanner) Alerts() ([]Alert, time.Time) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Alert(nil), s.cache...), s.lastScan
}

func (s *Scanner) collect(code string) []Alert {
	if s.store == nil {
		return []Alert{}
	}
	var list []*paradigms.Paradigm
	if code != "" {
		list = s.store.ListByStockCode(code)
	} else {
		list = s.store.List()
	}
	alerts := make([]Alert, 0)
	for _, p := range list {
		for _, ec := range s.evaluate(p.StockCode, p) {
			if ec.Status != "met" {
				continue
			}
			severity := "info"
			switch ec.Type {
			case "stop_loss":
				severity = "critical"
			case "take_profit":
				severity = "warning"
			}
			alerts = append(alerts, Alert{
				ParadigmID: p.ID, StockCode: p.StockCode, StockName: p.StockName,
				Side: p.Side, Type: ec.Type, Condition: ec.Condition,
				Status: ec.Status, Value: ec.Value, Severity: severity,
			})
		}
	}
	return alerts
}

func (s *Scanner) evaluate(stockCode string, p *paradigms.Paradigm) []EvaluatedCondition {
	if p == nil {
		return nil
	}
	indicator := s.fetchIndicator(stockCode)
	if indicator == nil {
		return nil
	}
	var results []EvaluatedCondition
	for _, c := range p.BuyConds {
		ec := EvaluatedCondition{Condition: formatConditionText(c), Type: "buy"}
		evaluateSingleCondition(&ec, c, indicator)
		results = append(results, ec)
	}
	for _, c := range p.SellConds.TakeProfit {
		ec := EvaluatedCondition{Condition: formatConditionText(c), Type: "take_profit"}
		evaluateSingleCondition(&ec, c, indicator)
		results = append(results, ec)
	}
	for _, c := range p.SellConds.StopLoss {
		ec := EvaluatedCondition{Condition: formatConditionText(c), Type: "stop_loss"}
		evaluateSingleCondition(&ec, c, indicator)
		results = append(results, ec)
	}
	return results
}

func (s *Scanner) fetchIndicator(stockCode string) map[string]float64 {
	if s.fetcher == nil {
		return nil
	}
	klines, err := s.fetcher.FetchKlineAll(stockCode, 0)
	if err != nil || len(klines) < 20 {
		if err != nil {
			log.Printf("paradigm alert: fetch klines %s: %v", stockCode, err)
		}
		return nil
	}
	result := make(map[string]float64)
	last, prev := klines[len(klines)-1], klines[len(klines)-2]
	result["close"], result["prev_close"] = last.Close, prev.Close
	result["volume"], result["prev_volume"] = last.Volume, prev.Volume
	for _, period := range []int{5, 10, 20, 60} {
		if len(klines) >= period {
			result[fmt.Sprintf("ma%d", period)] = calcSMA(klines, period, len(klines)-1)
		}
		if len(klines) >= period+1 {
			result[fmt.Sprintf("prev_ma%d", period)] = calcSMA(klines, period, len(klines)-2)
		}
	}
	if len(klines) >= 60 {
		sum := 0.0
		for i := len(klines) - 60; i < len(klines); i++ {
			sum += klines[i].Close
		}
		result["ma60"] = sum / 60
	}
	if len(klines) >= 20 {
		volSum := 0.0
		for i := len(klines) - 20; i < len(klines); i++ {
			volSum += klines[i].Volume
		}
		result["avg_volume_20"] = volSum / 20
	}
	if len(klines) >= 26 {
		ema12, ema26 := calcEMA(klines, 12), calcEMA(klines, 26)
		if ema12 > 0 && ema26 > 0 {
			result["macd_dif"] = ema12 - ema26
		}
		prev12, prev26 := calcEMA(klines[:len(klines)-1], 12), calcEMA(klines[:len(klines)-1], 26)
		if prev12 > 0 && prev26 > 0 {
			result["prev_macd_dif"] = prev12 - prev26
		}
	}
	if len(klines) >= 15 {
		result["rsi14"] = calcRSI(klines, 14)
	}
	return result
}

func formatConditionText(c paradigms.Condition) string {
	if c.Operator == "describe" || c.Value == "" {
		return c.Indicator
	}
	return fmt.Sprintf("%s %s %s", c.Indicator, c.Operator, c.Value)
}

func evaluateSingleCondition(ec *EvaluatedCondition, c paradigms.Condition, indicator map[string]float64) {
	if evaluateStructuredCondition(ec, c, indicator) {
		return
	}
	text := strings.ToLower(ec.Condition)
	close, hasClose := indicator["close"]
	if strings.Contains(text, "ma20") && strings.Contains(text, "ma10") {
		if ma20, ok := indicator["ma20"]; ok {
			if ma10, ok := indicator["ma10"]; ok {
				ec.Value = fmt.Sprintf("MA20=%.2f, MA10=%.2f", ma20, ma10)
				ec.Status = boolStatus(ma20 > ma10)
				return
			}
		}
	}
	if strings.Contains(text, "ma60") && hasClose {
		if ma60, ok := indicator["ma60"]; ok {
			ec.Value = fmt.Sprintf("当前价=%.2f, MA60=%.2f", close, ma60)
			switch {
			case strings.Contains(text, ">"), strings.Contains(text, "上方"):
				ec.Status = boolStatus(close > ma60)
			case strings.Contains(text, "<"), strings.Contains(text, "跌破"):
				ec.Status = boolStatus(close < ma60)
			}
			return
		}
	}
	if rsi, ok := indicator["rsi14"]; ok && strings.Contains(text, "rsi") {
		ec.Value = fmt.Sprintf("RSI14=%.1f", rsi)
		switch {
		case strings.Contains(text, "> 70"), strings.Contains(text, ">70"), strings.Contains(text, "超买"):
			ec.Status = boolStatus(rsi > 70)
		case strings.Contains(text, "< 30"), strings.Contains(text, "<30"), strings.Contains(text, "超卖"):
			ec.Status = boolStatus(rsi < 30)
		default:
			ec.Status = "unknown"
			ec.Value = fmt.Sprintf("RSI14=%.1f (阈值未明确)", rsi)
		}
		return
	}
	if dif, ok := indicator["macd_dif"]; ok && strings.Contains(text, "macd") {
		ec.Value = fmt.Sprintf("MACD DIF=%.4f", dif)
		switch {
		case strings.Contains(text, "死叉"), strings.Contains(text, "dif < 0"):
			ec.Status = boolStatus(dif < 0)
		case strings.Contains(text, "金叉"), strings.Contains(text, "dif > 0"):
			ec.Status = boolStatus(dif > 0)
		}
		return
	}
	if vol, ok := indicator["volume"]; ok {
		if avg, ok := indicator["avg_volume_20"]; ok && (strings.Contains(text, "成交量") || strings.Contains(text, "量")) {
			ratio := vol / avg
			ec.Value = fmt.Sprintf("量比=%.2f (量=%.0f, 20日均量=%.0f)", ratio, vol, avg)
			ec.Status = boolStatus(ratio > 1.2)
			return
		}
	}
	if (strings.Contains(text, "跌破") || strings.Contains(text, "突破")) && hasClose {
		if price := extractPrice(ec.Condition); price > 0 {
			ec.Value = fmt.Sprintf("当前价=%.2f, 关键价=%.2f", close, price)
			if strings.Contains(text, "跌破") {
				ec.Status = boolStatus(close < price)
			} else {
				ec.Status = boolStatus(close > price)
			}
			return
		}
	}
	ec.Status = "unknown"
	ec.Value = "无法自动匹配"
}

func evaluateStructuredCondition(ec *EvaluatedCondition, c paradigms.Condition, indicator map[string]float64) bool {
	op := strings.ToLower(strings.TrimSpace(c.Operator))
	if op == "" || op == "describe" {
		return false
	}
	leftName := paradigms.NormalizeIndicator(c.Indicator)
	left, ok := indicator[leftName]
	if !ok {
		return false
	}
	right, rightLabel, ok := resolveConditionValue(c.Value, indicator)
	if !ok && op != "between" {
		return false
	}
	ec.Value = fmt.Sprintf("%s=%.4f, %s=%.4f", leftName, left, rightLabel, right)
	switch op {
	case "gt", ">":
		ec.Status = boolStatus(left > right)
	case "lt", "<":
		ec.Status = boolStatus(left < right)
	case "near":
		tolerance := 0.03
		if right != 0 && absFloat(left-right)/absFloat(right) <= tolerance {
			ec.Status = "met"
		} else {
			ec.Status = "not_met"
		}
	case "between":
		lo, hi, ok := parseRange(c.Value)
		if !ok {
			return false
		}
		ec.Value = fmt.Sprintf("%s=%.4f, range=%.4f-%.4f", leftName, left, lo, hi)
		ec.Status = boolStatus(left >= lo && left <= hi)
	case "cross_above", "cross_below":
		prevLeft, prevRight, ok := resolvePreviousPair(leftName, c.Value, indicator)
		if !ok {
			return false
		}
		ec.Value = fmt.Sprintf("%s prev=%.4f now=%.4f, %s prev=%.4f now=%.4f", leftName, prevLeft, left, rightLabel, prevRight, right)
		if op == "cross_above" {
			ec.Status = boolStatus(prevLeft <= prevRight && left > right)
		} else {
			ec.Status = boolStatus(prevLeft >= prevRight && left < right)
		}
	default:
		return false
	}
	return true
}

func resolvePreviousPair(leftName, rightRaw string, indicator map[string]float64) (float64, float64, bool) {
	prevLeft, ok := indicator["prev_"+leftName]
	if !ok {
		return 0, 0, false
	}
	rightName := paradigms.NormalizeIndicator(rightRaw)
	if prevRight, ok := indicator["prev_"+rightName]; ok {
		return prevLeft, prevRight, true
	}
	right, _, ok := resolveConditionValue(rightRaw, indicator)
	return prevLeft, right, ok
}

func resolveConditionValue(v string, indicator map[string]float64) (float64, string, bool) {
	label := paradigms.NormalizeIndicator(v)
	if val, ok := indicator[label]; ok {
		return val, label, true
	}
	trimmed := strings.Trim(strings.TrimSpace(v), "%")
	f, err := strconv.ParseFloat(trimmed, 64)
	if err == nil {
		return f, trimmed, true
	}
	return 0, label, false
}

func parseRange(v string) (float64, float64, bool) {
	v = strings.ReplaceAll(v, "至", "-")
	v = strings.ReplaceAll(v, "~", "-")
	parts := strings.Split(v, "-")
	if len(parts) != 2 {
		return 0, 0, false
	}
	a, err1 := strconv.ParseFloat(strings.TrimSpace(strings.Trim(parts[0], "%")), 64)
	b, err2 := strconv.ParseFloat(strings.TrimSpace(strings.Trim(parts[1], "%")), 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	if a > b {
		a, b = b, a
	}
	return a, b, true
}

func extractPrice(text string) float64 {
	for i := 0; i < len(text); i++ {
		if text[i] >= '0' && text[i] <= '9' {
			j := i
			for j < len(text) && ((text[j] >= '0' && text[j] <= '9') || text[j] == '.') {
				j++
			}
			var price float64
			if _, err := fmt.Sscanf(text[i:j], "%f", &price); err == nil && price > 0 {
				return price
			}
		}
	}
	return 0
}

func calcSMA(klines []*protocol.Kline, period, end int) float64 {
	if end < 0 || end >= len(klines) || end-period+1 < 0 {
		return 0
	}
	sum := 0.0
	for i := end - period + 1; i <= end; i++ {
		sum += klines[i].Close
	}
	return sum / float64(period)
}

func calcEMA(klines []*protocol.Kline, period int) float64 {
	if len(klines) < period {
		return 0
	}
	sum := 0.0
	for i := 0; i < period; i++ {
		sum += klines[i].Close
	}
	ema := sum / float64(period)
	multiplier := 2.0 / float64(period+1)
	for i := period; i < len(klines); i++ {
		ema = (klines[i].Close-ema)*multiplier + ema
	}
	return ema
}

func calcRSI(klines []*protocol.Kline, period int) float64 {
	if len(klines) < period+1 {
		return 0
	}
	gains, losses := 0.0, 0.0
	for i := len(klines) - period; i < len(klines); i++ {
		change := klines[i].Close - klines[i-1].Close
		if change > 0 {
			gains += change
		} else {
			losses -= change
		}
	}
	if losses == 0 {
		return 100
	}
	rs := gains / losses
	return 100 - 100/(1+rs)
}

func boolStatus(v bool) string {
	if v {
		return "met"
	}
	return "not_met"
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
