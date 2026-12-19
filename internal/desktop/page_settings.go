package desktop

import (
	"fmt"
	"strconv"
	"strings"
)

func (f *Facade) settingsPage() (PageData, error) {
	cfg := f.cfg
	if cfg == nil {
		return PageData{}, fmt.Errorf("配置不可用")
	}
	p := PageData{
		Title:   "配置",
		Columns: []PageColumn{{"key", "配置项"}, {"value", "值"}},
	}
	add := func(key, value string) {
		p.Rows = append(p.Rows, pageRow(map[string]string{"key": key, "value": value}))
	}
	add("数据库驱动", cfg.Database.Driver)
	add("数据库文件", cfg.Database.DSN)
	add("TDX 主机", strings.Join(cfg.TDX.Hosts, ", "))
	add("缓存后端", cfg.Cache.Backend)
	add("缓存目录", cfg.Cache.Dir)
	add("Agent 启用", strconv.FormatBool(cfg.Agent.Enabled))
	add("Agent Provider", cfg.Agent.Provider)
	add("Agent 模型", cfg.Agent.Model)
	add("Agent 会话", cfg.Agent.Session)
	add("Agent BaseURL", cfg.Agent.BaseURL)
	add("API Key 环境变量", cfg.Agent.APIKeyEnv)
	add("流式输出", strconv.FormatBool(cfg.Agent.Streaming))
	add("请求超时", cfg.Agent.Timeout)
	add("最大 Token", strconv.Itoa(cfg.Agent.MaxTokens))
	p.Note = "只读展示；密钥只读取环境变量名，不展示密钥值。HTTP 令牌相关配置已随传输层下线。"
	return p, nil
}
