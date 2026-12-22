package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	yaml "gopkg.in/yaml.v3"
)

// Config 架构定义。TongStock 只有 CLI 与 MyGo 桌面端两种形态，不再有
// HTTP 服务配置（server.port / bind_address / access_token 已移除）。
type Config struct {
	TDX      TDXConfig      `yaml:"tdx"`
	Cache    CacheConfig    `yaml:"cache"`
	Database DatabaseConfig `yaml:"database"`
	Agent    AgentConfig    `yaml:"agent"`
	Sync     SyncConfig     `yaml:"sync"`
	Universe UniverseConfig `yaml:"universe"`
}

// UniverseConfig 股票池配置：方法不声明股票池时用哪个池。
type UniverseConfig struct {
	// DefaultPool 是默认池的 ID（universe_usable / universe_main /
	// universe_gem / universe_star / universe_beijing，或 pool:<股票池ID>）。
	// 留空 = 内置默认池（全市场可交易）。
	DefaultPool string `yaml:"default_pool"`
}

// SyncConfig 数据同步配置：桌面端开着的时候怎么自己把数据保持新鲜。
type SyncConfig struct {
	// AutoIntervalMinutes 是交易时段内自动同步关注代码（自选股、持仓）
	// 的间隔，单位分钟。0 表示用默认的 5 分钟，负数表示不自动同步。
	AutoIntervalMinutes int `yaml:"auto_interval_minutes"`
	// AutoRevalidateMethods 表示全市场数据更新完之后，自动用新数据重跑
	// 方法库里每个方法的验证。默认关闭：重验是一次全池回测，代价不小。
	AutoRevalidateMethods bool `yaml:"auto_revalidate_methods"`
}

// DefaultAutoSyncMinutes 是自动同步的默认间隔。
const DefaultAutoSyncMinutes = 5

// AutoInterval 是自动同步的间隔：0（未配置）用默认的 5 分钟，负数是
// 关掉自动同步，正数是配置的分钟数。
func (c SyncConfig) AutoInterval() time.Duration {
	if c.AutoIntervalMinutes < 0 {
		return 0
	}
	minutes := c.AutoIntervalMinutes
	if minutes == 0 {
		minutes = DefaultAutoSyncMinutes
	}
	return time.Duration(minutes) * time.Minute
}

// TDXConfig 通达信相关配置
type TDXConfig struct {
	Hosts []string `yaml:"hosts"`
}

// CacheConfig 缓存配置
type CacheConfig struct {
	Backend string `yaml:"backend"`
	Dir     string `yaml:"dir"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Driver string `yaml:"driver"`
	DSN    string `yaml:"dsn"`
}

// AgentConfig AI Agent 配置。模型访问统一走 TongStock 自有的
// OpenAI-compatible 适配层，配置只有一组字段：provider / base_url /
// api_key_env / model（外加 timeout / max_tokens / streaming 三个可选项）。
type AgentConfig struct {
	Enabled bool `yaml:"enabled"`
	// Provider is the provider family name used for diagnostics and the
	// default API-key environment variable, e.g. "deepseek" or "openai".
	Provider string `yaml:"provider"`
	// BaseURL is the OpenAI-compatible endpoint, e.g.
	// "https://api.deepseek.com/v1". Required when the agent capability runs a
	// remote provider.
	BaseURL   string `yaml:"base_url"`
	APIKeyEnv string `yaml:"api_key_env"`
	// Timeout is the per-request provider timeout as a Go duration string
	// ("60s", "1m30s"). Empty keeps the adapter default.
	Timeout string `yaml:"timeout"`
	// MaxTokens caps the completion length for every request. Zero keeps the
	// adapter default.
	MaxTokens int `yaml:"max_tokens"`
	// Streaming records the preferred response mode. It is a caller-side
	// preference: the adapter still streams when the caller asks for it.
	Streaming bool `yaml:"streaming"`
	// AgentPaths is an ordered, file-level replacement list. It does not merge
	// with defaults when a configuration file supplies one or more paths.
	AgentPaths []string `yaml:"agent_paths"`
	Model      string   `yaml:"model"`
	Session    string   `yaml:"session"`
	// Defaults maps a usage scenario to the default agent ID. It is the
	// single place where "which agent serves which scene" is declared;
	// both the CLI and the desktop UI read it from this section.
	Defaults AgentScenarioDefaults `yaml:"defaults"`

	// Agent and StockAgent are the legacy flat fields. They still load and
	// feed the corresponding scenario when that scenario is not set under
	// defaults, so existing config.yaml files keep working. Prefer defaults.
	Agent      string `yaml:"agent"`
	StockAgent string `yaml:"stock_agent"`

	// Retired legacy fields. They are parsed only so Load can reject them with
	// an actionable migration error (see Validate); nothing reads their
	// values. Keeping the YAML tags is what makes the rejection possible at
	// all: without them an old config would be silently ignored.
	LegacyBackend string `yaml:"backend"`
	LegacyHome    string `yaml:"home"`
	LegacyConfig  string `yaml:"config"`
	LegacyAPIBase string `yaml:"api_base"`
}

// AgentScenarioDefaults declares the default agent per usage scenario.
type AgentScenarioDefaults struct {
	// Chat is the general conversation default: the /agent page, API
	// requests without an explicit agent, and transcript lookup.
	Chat string `yaml:"chat"`
	// Stock is the stock-detail analysis panel default.
	Stock string `yaml:"stock"`
}

// ErrLegacyAgentConfig reports an agent section that still relies on the
// retired runtime fields (backend / home / config / api_base). TongStock has a
// single runtime now, so these fields are a hard configuration error instead
// of a silent backend switch.
var ErrLegacyAgentConfig = errors.New("agent 配置使用了已退役字段")

// MigrationDocHint points at the field-by-field migration table.
const MigrationDocHint = "迁移表见 README.md「Agent 配置迁移」"

// Validate rejects retired fields and malformed option values. Every caller
// that reads config.yaml must run it before using the agent section: a
// leftover `backend: <runtime>` has to fail loudly rather than select a
// runtime that no longer exists.
func (c AgentConfig) Validate() error {
	var legacy []string
	for _, field := range []struct{ name, value string }{
		{"backend", c.LegacyBackend},
		{"home", c.LegacyHome},
		{"config", c.LegacyConfig},
	} {
		if v := strings.TrimSpace(field.value); v != "" {
			legacy = append(legacy, field.name+": "+v)
		}
	}
	if len(legacy) > 0 {
		return fmt.Errorf("%w（%s）：请改用 provider / base_url / api_key_env / model，%s",
			ErrLegacyAgentConfig, strings.Join(legacy, "，"), MigrationDocHint)
	}
	if v := strings.TrimSpace(c.LegacyAPIBase); v != "" {
		return fmt.Errorf("%w（api_base: %s）：请改用 base_url，%s", ErrLegacyAgentConfig, v, MigrationDocHint)
	}
	if _, err := c.ParseTimeout(); err != nil {
		return err
	}
	return nil
}

// ParseTimeout turns the YAML timeout string into a duration. Empty means the
// adapter default applies.
func (c AgentConfig) ParseTimeout() (time.Duration, error) {
	value := strings.TrimSpace(c.Timeout)
	if value == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("agent.timeout %q 不是合法的时长（示例：60s、1m30s）", c.Timeout)
	}
	return d, nil
}

// ExpandHome resolves a leading "~/" against the current user's home
// directory. Every entrypoint runs agent paths through it so a single
// config.yaml value behaves identically in CLI and desktop.
func ExpandHome(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, strings.TrimPrefix(value, "~/"))
		}
	}
	return value
}

// DefaultConfig 返回一个包含默认值的 Config 实例
func DefaultConfig() *Config {
	return &Config{
		TDX:      TDXConfig{Hosts: nil},
		Cache:    CacheConfig{Backend: "sqlite", Dir: CacheDir()},
		Database: DatabaseConfig{Driver: "sqlite3", DSN: DBPath()},
		Sync:     SyncConfig{AutoIntervalMinutes: DefaultAutoSyncMinutes},
	}
}

func defaultConfigTemplate() string {
	return `# TongStock 配置文件
# 通达信股票数据工具配置
# TongStock 只有 CLI 与桌面端两种形态，不再提供 HTTP 服务。

# 通达信服务器配置
tdx:
  # 服务器地址列表 (留空使用内置默认地址)
  # hosts:
  #   - "124.71.187.122:7709"
  #   - "122.51.120.217:7709"

# 缓存配置
cache:
  # 缓存后端: sqlite 或 file
  backend: sqlite
  # 缓存目录 (留空使用默认路径 ~/.tongstock/cache)
  # dir: ~/.tongstock/cache

# 数据库配置 (用于 K 线、交易日历等)
database:
  # TongStock 正式仅支持 sqlite3
  driver: sqlite3
  # 连接字符串
  # dsn: ~/.tongstock/cache/tongstock.db

# 数据同步配置（桌面端开着的时候自动保持数据新鲜）
# 交易时段内每隔 auto_interval_minutes 分钟同步一次自选股与持仓的日线。
sync:
  auto_interval_minutes: 5
  # 数据更新后自动用新数据重跑方法库里每个方法的验证（默认关闭）。
  # 重验是一次全池回测，代价不小；打开后每次全市场数据更新都会触发。
  # auto_revalidate_methods: false

# 股票池配置：方法不声明股票池时用哪个池（默认全市场可交易）。
# 可选值：universe_usable / universe_main / universe_gem / universe_star /
# universe_beijing，或 pool:<「股票池」页里自建池的ID>。
# universe:
#   default_pool: universe_usable

# AI Agent 配置（可选；桌面端与 CLI 共用同一段配置）
# 模型访问统一走 TongStock 自有的 OpenAI-compatible 适配层。
# 旧字段 backend / home / config 已退役：仍配置它们会在启动时直接报错，
# 字段对应关系见 README「Agent 配置迁移」。
# agent:
#   enabled: true
#   provider: deepseek
#   base_url: https://api.deepseek.com/v1
#   api_key_env: DEEPSEEK_API_KEY
#   model: deepseek-chat
#   # timeout: 60s          # 单次请求超时，留空用适配层默认值
#   # max_tokens: 4096      # 单次补全 token 上限，留空用适配层默认值
#   # streaming: true       # 优先流式返回（客户端仍可选择非流式接口）
#   # agent_paths: [~/.tongstock/agents]
#   session: ""
#   # 按场景声明默认角色（CLI 与桌面端都从这里取）
#   defaults:
#     chat: stock-analyst    # 通用对话：/agent 页、不带 agent 的 API 请求
#     stock: stock-analyst   # 个股详情分析面板
#
# 常见兼容端点：DeepSeek https://api.deepseek.com/v1、
# OpenRouter https://openrouter.ai/api/v1、Ollama http://localhost:11434/v1、
# vLLM http://localhost:8000/v1。
`
}

// Load 读取并合并配置，若无配置文件则写入默认模板并返回默认配置。
// 合并优先级：config.yaml > 内置默认值。
func Load() (*Config, error) {
	if err := EnsureHomeDir(); err != nil {
		return nil, err
	}
	path := ConfigPath()

	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := writeDefaultConfig(path); err != nil {
			return nil, err
		}
		return DefaultConfig(), nil
	} else if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseConfig(data)
}

// parseConfig validates and merges one config.yaml payload. It is the single
// place where retired agent fields are rejected, shared by Load and tests.
// 合并优先级：config.yaml > 内置默认值。
func parseConfig(data []byte) (*Config, error) {
	tmp := &Config{}
	if err := yaml.Unmarshal(data, tmp); err != nil {
		return nil, err
	}
	if err := tmp.Agent.Validate(); err != nil {
		return nil, err
	}

	merged := DefaultConfig()
	if len(tmp.TDX.Hosts) > 0 {
		merged.TDX.Hosts = tmp.TDX.Hosts
	}
	if tmp.Cache.Backend != "" {
		merged.Cache.Backend = tmp.Cache.Backend
	}
	if tmp.Cache.Dir != "" {
		merged.Cache.Dir = tmp.Cache.Dir
	}
	if merged.Cache.Dir == "" {
		merged.Cache.Dir = CacheDir()
	}
	if tmp.Database.Driver != "" {
		merged.Database.Driver = tmp.Database.Driver
	}
	if tmp.Database.DSN != "" {
		merged.Database.DSN = tmp.Database.DSN
	}
	if tmp.Agent.Enabled {
		merged.Agent.Enabled = tmp.Agent.Enabled
	}
	if tmp.Agent.Model != "" {
		merged.Agent.Model = tmp.Agent.Model
	}
	if tmp.Agent.Provider != "" {
		merged.Agent.Provider = tmp.Agent.Provider
	}
	if tmp.Agent.BaseURL != "" {
		merged.Agent.BaseURL = tmp.Agent.BaseURL
	}
	if tmp.Agent.APIKeyEnv != "" {
		merged.Agent.APIKeyEnv = tmp.Agent.APIKeyEnv
	}
	if tmp.Agent.Timeout != "" {
		merged.Agent.Timeout = tmp.Agent.Timeout
	}
	if tmp.Agent.MaxTokens != 0 {
		merged.Agent.MaxTokens = tmp.Agent.MaxTokens
	}
	if tmp.Agent.Streaming {
		merged.Agent.Streaming = tmp.Agent.Streaming
	}
	if len(tmp.Agent.AgentPaths) > 0 {
		// A configured list intentionally replaces the default list. Path order is
		// significant because later custom agent definitions override earlier ones.
		merged.Agent.AgentPaths = append([]string(nil), tmp.Agent.AgentPaths...)
	}
	if tmp.Agent.Agent != "" {
		merged.Agent.Agent = tmp.Agent.Agent
	}
	if tmp.Agent.Session != "" {
		merged.Agent.Session = tmp.Agent.Session
	}
	if tmp.Agent.Defaults.Chat != "" {
		merged.Agent.Defaults.Chat = tmp.Agent.Defaults.Chat
	}
	if tmp.Agent.Defaults.Stock != "" {
		merged.Agent.Defaults.Stock = tmp.Agent.Defaults.Stock
	}
	if tmp.Agent.StockAgent != "" {
		merged.Agent.StockAgent = tmp.Agent.StockAgent
	}
	if tmp.Sync.AutoIntervalMinutes != 0 {
		merged.Sync.AutoIntervalMinutes = tmp.Sync.AutoIntervalMinutes
	}
	merged.Sync.AutoRevalidateMethods = tmp.Sync.AutoRevalidateMethods
	if pool := strings.TrimSpace(tmp.Universe.DefaultPool); pool != "" {
		merged.Universe.DefaultPool = pool
	}

	return merged, nil
}

// Save 将 Config 写入配置文件。写入是原子的：先写同目录下的临时文件，
// 落盘后再改名覆盖配置文件。进程在任意时刻退出，配置文件要么是旧的完整
// 内容，要么是新的完整内容，不会留下半个文件。
func Save(cfg *Config) error {
	if err := EnsureHomeDir(); err != nil {
		return err
	}
	path := ConfigPath()
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0644)
}

// writeFileAtomic 把 data 原子地写到 path：同目录的临时文件写好并落盘后，
// 改名覆盖目标文件。同一文件系统内的改名是原子的，读者要么看到旧内容，
// 要么看到新内容。
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func writeDefaultConfig(path string) error {
	template := defaultConfigTemplate()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(template), 0644)
}
