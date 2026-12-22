package desktop

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/universe"
	"github.com/sjzsdu/tongstock/pkg/config"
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
	p.Note = "桌面端的配置页可直接编辑并保存；密钥只读取环境变量名，不展示密钥值。数据库与缓存路径只读，修改需重启。"
	return p, nil
}

// SettingsView is the 配置 page's read model: the fields the user edits,
// and the ones that are read only. The secret itself is never in it — only
// the name of the environment variable that holds it, and whether that
// variable is set.
type SettingsView struct {
	AgentEnabled bool   `json:"agent_enabled"`
	Provider     string `json:"provider"`
	BaseURL      string `json:"base_url"`
	Model        string `json:"model"`
	APIKeyEnv    string `json:"api_key_env"`
	APIKeySet    bool   `json:"api_key_set"`
	Timeout      string `json:"timeout"`
	MaxTokens    string `json:"max_tokens"`
	Streaming    bool   `json:"streaming"`
	Session      string `json:"session"`
	TDXHosts     string `json:"tdx_hosts"`
	// AutoSyncMinutes is the interval of the periodic sync of the watched
	// codes, in minutes; empty means the default applies.
	AutoSyncMinutes string `json:"auto_sync_minutes"`
	// AutoRevalidateMethods says whether the methods are re-validated with
	// the new data after a full-market data update.
	AutoRevalidateMethods bool `json:"auto_revalidate_methods"`
	// DefaultPool is the pool a method uses when it does not declare one.
	DefaultPool string `json:"default_pool"`
	// The read-only ones: the database and the cache are opened when the
	// app starts, so changing them needs a restart.
	DatabaseDriver string `json:"database_driver"`
	DatabaseDSN    string `json:"database_dsn"`
	CacheBackend   string `json:"cache_backend"`
	CacheDir       string `json:"cache_dir"`
	ConfigPath     string `json:"config_path"`
}

// SettingsInput is what the user typed on the 配置 page.
type SettingsInput struct {
	AgentEnabled    bool   `json:"agent_enabled"`
	Provider        string `json:"provider"`
	BaseURL         string `json:"base_url"`
	Model           string `json:"model"`
	APIKeyEnv       string `json:"api_key_env"`
	Timeout         string `json:"timeout"`
	MaxTokens       string `json:"max_tokens"`
	Streaming       bool   `json:"streaming"`
	Session         string `json:"session"`
	TDXHosts        string `json:"tdx_hosts"`
	AutoSyncMinutes string `json:"auto_sync_minutes"`
	// AutoRevalidateMethods 是「数据更新后自动重验」这个开关。
	AutoRevalidateMethods bool `json:"auto_revalidate_methods"`
	// DefaultPool 是不声明股票池时用的默认池。
	DefaultPool string `json:"default_pool"`
}

// ConfigIssue is one thing that is wrong with the configuration. It says
// what to do, in Chinese, so that the user can act on it without leaving
// the page.
type ConfigIssue struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// settingsHostsText is the comma separated text of the hosts of the
// configuration, as the input shows them.
func settingsHostsText(hosts []string) string {
	out := make([]string, 0, len(hosts))
	for _, host := range hosts {
		if host = strings.TrimSpace(host); host != "" {
			out = append(out, host)
		}
	}
	return strings.Join(out, ", ")
}

// settingsHosts is the list of hosts of the comma separated text.
func settingsHosts(text string) []string {
	parts := strings.Split(text, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// settingsView is the configuration as the page shows it.
func settingsView(cfg *config.Config) SettingsView {
	if cfg == nil {
		return SettingsView{}
	}
	view := SettingsView{
		AgentEnabled:          cfg.Agent.Enabled,
		Provider:              cfg.Agent.Provider,
		BaseURL:               cfg.Agent.BaseURL,
		Model:                 cfg.Agent.Model,
		APIKeyEnv:             cfg.Agent.APIKeyEnv,
		Timeout:               cfg.Agent.Timeout,
		MaxTokens:             settingsMaxTokens(cfg.Agent.MaxTokens),
		Streaming:             cfg.Agent.Streaming,
		Session:               cfg.Agent.Session,
		TDXHosts:              settingsHostsText(cfg.TDX.Hosts),
		AutoSyncMinutes:       settingsAutoSyncMinutes(cfg.Sync),
		AutoRevalidateMethods: cfg.Sync.AutoRevalidateMethods,
		DefaultPool:           settingsDefaultPool(cfg),
		DatabaseDriver:        cfg.Database.Driver,
		DatabaseDSN:           cfg.Database.DSN,
		CacheBackend:          cfg.Cache.Backend,
		CacheDir:              cfg.Cache.Dir,
		ConfigPath:            config.ConfigPath(),
	}
	if env := strings.TrimSpace(cfg.Agent.APIKeyEnv); env != "" {
		// The value of the key is never read into the page: the page
		// only says whether the variable is set.
		value, ok := os.LookupEnv(env)
		view.APIKeySet = ok && strings.TrimSpace(value) != ""
	}
	return view
}

// settingsMaxTokens is the token limit as the input shows it: empty when
// the adapter default applies, so that an untouched configuration can be
// saved as it is.
func settingsMaxTokens(maxTokens int) string {
	if maxTokens <= 0 {
		return ""
	}
	return strconv.Itoa(maxTokens)
}

// settingsDefaultPool 是配置里的默认池：没配（或配的池不在目录里）就用
// 内置的默认池（全市场可交易）。
func settingsDefaultPool(cfg *config.Config) string {
	if cfg != nil {
		if id := strings.TrimSpace(cfg.Universe.DefaultPool); id != "" && universe.IsKnown(id) {
			return id
		}
	}
	return universe.DefaultPoolID
}

// settingsAutoSyncMinutes is the auto-sync interval as the input shows
// it: empty when the default applies, for the same reason.
func settingsAutoSyncMinutes(sync config.SyncConfig) string {
	if sync.AutoIntervalMinutes <= 0 {
		return ""
	}
	return strconv.Itoa(sync.AutoIntervalMinutes)
}

// settingsIssues are the things that are wrong with what the user typed.
// Every issue says what to do, in Chinese.
func settingsIssues(in SettingsInput) []ConfigIssue {
	issues := make([]ConfigIssue, 0)
	add := func(field, message string) {
		issues = append(issues, ConfigIssue{Field: field, Message: message})
	}
	base := strings.TrimSpace(in.BaseURL)
	switch {
	case base == "" && in.AgentEnabled:
		add("base_url", "Agent Base URL 未填写：启用 Agent 时必须填写 OpenAI 兼容端点地址")
	case base != "" && !validAgentURL(base):
		add("base_url", "Agent Base URL 不是合法的 http(s) 地址："+base)
	}
	if timeout := strings.TrimSpace(in.Timeout); timeout != "" {
		if _, err := time.ParseDuration(timeout); err != nil {
			add("timeout", "请求超时不是合法时长："+timeout+"（示例：60s、1m30s）")
		}
	}
	if tokens := strings.TrimSpace(in.MaxTokens); tokens != "" {
		n, err := strconv.Atoi(tokens)
		switch {
		case err != nil:
			add("max_tokens", "最大 Token 不是整数："+tokens)
		case n <= 0:
			add("max_tokens", "最大 Token 必须是正整数："+tokens)
		}
	}
	if minutes := strings.TrimSpace(in.AutoSyncMinutes); minutes != "" {
		n, err := strconv.Atoi(minutes)
		switch {
		case err != nil:
			add("auto_sync_minutes", "自动同步间隔不是整数："+minutes)
		case n < 1:
			add("auto_sync_minutes", "自动同步间隔至少 1 分钟："+minutes)
		}
	}
	if env := strings.TrimSpace(in.APIKeyEnv); env != "" && !validEnvName(env) {
		add("api_key_env", "API Key 环境变量名只能包含字母、数字和下划线："+env)
	}
	if in.AgentEnabled {
		if strings.TrimSpace(in.Model) == "" {
			add("model", "Agent 模型未填写：启用 Agent 时必须填写模型名")
		}
		if strings.TrimSpace(in.APIKeyEnv) == "" {
			add("api_key_env", "API Key 环境变量名未填写：密钥本身不写进配置，只写环境变量名")
		}
	}
	return issues
}

// validAgentURL says whether the base URL of the agent is an absolute
// http(s) address.
func validAgentURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return u.Host != ""
}

// validEnvName says whether the name of the environment variable that holds
// the API key is one an environment can hold.
func validEnvName(name string) bool {
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
		default:
			return false
		}
	}
	return name != ""
}

// settingsConfig is the configuration as the user typed it: the fields that
// change, on top of the configuration that is there. The secret is not part
// of it — only the name of the environment variable that holds it.
func settingsConfig(base *config.Config, in SettingsInput) (*config.Config, error) {
	if base == nil {
		return nil, fmt.Errorf("配置不可用")
	}
	next := *base
	agent := base.Agent
	agent.Enabled = in.AgentEnabled
	agent.Provider = strings.TrimSpace(in.Provider)
	agent.BaseURL = strings.TrimSpace(in.BaseURL)
	agent.Model = strings.TrimSpace(in.Model)
	agent.APIKeyEnv = strings.TrimSpace(in.APIKeyEnv)
	agent.Timeout = strings.TrimSpace(in.Timeout)
	agent.Streaming = in.Streaming
	agent.Session = strings.TrimSpace(in.Session)
	agent.MaxTokens = 0
	if tokens := strings.TrimSpace(in.MaxTokens); tokens != "" {
		n, err := strconv.Atoi(tokens)
		if err != nil {
			return nil, fmt.Errorf("最大 Token 不是整数：%s", tokens)
		}
		agent.MaxTokens = n
	}
	next.Agent = agent
	next.TDX = config.TDXConfig{Hosts: settingsHosts(in.TDXHosts)}
	next.Sync = config.SyncConfig{}
	if minutes := strings.TrimSpace(in.AutoSyncMinutes); minutes != "" {
		n, err := strconv.Atoi(minutes)
		if err != nil {
			return nil, fmt.Errorf("自动同步间隔不是整数：%s", minutes)
		}
		next.Sync.AutoIntervalMinutes = n
	}
	next.Sync.AutoRevalidateMethods = in.AutoRevalidateMethods
	next.Universe.DefaultPool = strings.TrimSpace(in.DefaultPool)
	return &next, nil
}
