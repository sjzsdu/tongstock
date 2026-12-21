package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestParseConfigReadsAgentProviderFields(t *testing.T) {
	cfg, err := parseConfig([]byte(`
agent:
  enabled: true
  provider: deepseek
  base_url: https://api.deepseek.com/v1
  api_key_env: DEEPSEEK_API_KEY
  model: deepseek-chat
  session: research
  timeout: 90s
  max_tokens: 2048
  streaming: true
  agent_paths: [~/.tongstock/agents]
  defaults:
    chat: stock-analyst
`))
	if err != nil {
		t.Fatalf("parseConfig: %v", err)
	}
	agent := cfg.Agent
	if !agent.Enabled || agent.Provider != "deepseek" || agent.BaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("agent = %+v, want provider/base_url parsed", agent)
	}
	if agent.APIKeyEnv != "DEEPSEEK_API_KEY" || agent.Model != "deepseek-chat" || agent.Session != "research" {
		t.Fatalf("agent = %+v, want api_key_env/model/session parsed", agent)
	}
	if agent.Timeout != "90s" || agent.MaxTokens != 2048 || !agent.Streaming {
		t.Fatalf("agent = %+v, want timeout/max_tokens/streaming parsed", agent)
	}
	if len(agent.AgentPaths) != 1 || agent.AgentPaths[0] != "~/.tongstock/agents" {
		t.Fatalf("agent paths = %#v", agent.AgentPaths)
	}
	if agent.Defaults.Chat != "stock-analyst" {
		t.Fatalf("defaults.chat = %q", agent.Defaults.Chat)
	}
	if d, err := agent.ParseTimeout(); err != nil || d != 90*time.Second {
		t.Fatalf("ParseTimeout() = (%v, %v), want 90s", d, err)
	}
}

// legacyRuntimeValue is what real upgraded configs carry in the retired
// `backend` key. Validate does not special-case it (any non-empty value is
// rejected), but the fixture keeps it so the production scenario stays
// covered verbatim.
const legacyRuntimeValue = "picoclaw"

// Retired runtime-era fields must fail loudly with an actionable message.
// Silently ignoring them would leave the user pointing at a runtime that no
// longer exists.
func TestParseConfigRejectsRetiredAgentFields(t *testing.T) {
	tests := []struct {
		name     string
		yaml     string
		wantHint []string
	}{
		{
			name:     "backend runtime name",
			yaml:     "agent:\n  enabled: true\n  backend: " + legacyRuntimeValue + "\n",
			wantHint: []string{"backend: " + legacyRuntimeValue, "provider", "base_url", "api_key_env", "model", "Agent 配置迁移"},
		},
		{
			name:     "home only",
			yaml:     "agent:\n  enabled: true\n  home: /opt/legacy-agent\n",
			wantHint: []string{"home: /opt/legacy-agent", "provider", "base_url", "api_key_env", "model", "Agent 配置迁移"},
		},
		{
			name:     "config only",
			yaml:     "agent:\n  enabled: true\n  config: /opt/legacy-agent/config.json\n",
			wantHint: []string{"config: /opt/legacy-agent/config.json", "provider", "base_url", "api_key_env", "model", "Agent 配置迁移"},
		},
		{
			name:     "api_base rename",
			yaml:     "agent:\n  enabled: true\n  api_base: https://api.deepseek.com/v1\n",
			wantHint: []string{"api_base", "base_url", "Agent 配置迁移"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseConfig([]byte(tt.yaml))
			if !errors.Is(err, ErrLegacyAgentConfig) {
				t.Fatalf("error = %v, want ErrLegacyAgentConfig", err)
			}
			for _, hint := range tt.wantHint {
				if !strings.Contains(err.Error(), hint) {
					t.Fatalf("error = %q, want it to mention %q", err, hint)
				}
			}
		})
	}
}

func TestParseConfigRejectsInvalidTimeout(t *testing.T) {
	_, err := parseConfig([]byte("agent:\n  timeout: soon\n"))
	if err == nil || !strings.Contains(err.Error(), "agent.timeout") {
		t.Fatalf("error = %v, want explicit agent.timeout error", err)
	}
}

// Empty agent/session/model must keep parsing and stay empty so the service
// layer applies its defaults; an absent agent section is not an error.
func TestParseConfigAllowsEmptyAgentDefaults(t *testing.T) {
	cfg, err := parseConfig([]byte("tdx:\n  hosts: [127.0.0.1:7709]\n"))
	if err != nil {
		t.Fatalf("parseConfig: %v", err)
	}
	if cfg.Agent.Enabled || cfg.Agent.Model != "" || cfg.Agent.Session != "" || cfg.Agent.BaseURL != "" {
		t.Fatalf("agent = %+v, want zero values from an absent section", cfg.Agent)
	}
	if len(cfg.TDX.Hosts) != 1 || cfg.TDX.Hosts[0] != "127.0.0.1:7709" {
		t.Fatalf("tdx.hosts = %#v, want parsed hosts", cfg.TDX.Hosts)
	}
}

// The retired HTTP server settings are gone: a config.yaml that still carries
// them must not resurrect a port/token in the loaded config.
func TestParseConfigIgnoresRetiredServerSettings(t *testing.T) {
	cfg, err := parseConfig([]byte("server:\n  port: 8200\n  bind_address: 0.0.0.0\n  access_token: secret\n"))
	if err != nil {
		t.Fatalf("parseConfig: %v", err)
	}
	if _, ok := reflect.TypeOf(*cfg).FieldByName("Server"); ok {
		t.Fatal("Config must not carry a Server section after the HTTP transport was removed")
	}
}

// The auto-sync interval is read from the `sync` section; an absent one
// keeps the default, and a negative one turns the periodic sync off.
func TestParseConfigReadsTheAutoSyncInterval(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want time.Duration
	}{
		{"absent", "tdx:\n  hosts: [127.0.0.1:7709]\n", 5 * time.Minute},
		{"configured", "sync:\n  auto_interval_minutes: 15\n", 15 * time.Minute},
		{"explicit default", "sync:\n  auto_interval_minutes: 0\n", 5 * time.Minute},
		{"disabled", "sync:\n  auto_interval_minutes: -1\n", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := parseConfig([]byte(tc.yaml))
			if err != nil {
				t.Fatalf("parseConfig: %v", err)
			}
			if got := cfg.Sync.AutoInterval(); got != tc.want {
				t.Fatalf("AutoInterval() = %v, want %v", got, tc.want)
			}
		})
	}
}

// The default configuration is what a fresh install runs with: five
// minutes between two auto-syncs.
func TestDefaultConfigAutoSyncsEveryFiveMinutes(t *testing.T) {
	if got := DefaultConfig().Sync.AutoInterval(); got != 5*time.Minute {
		t.Fatalf("DefaultConfig().Sync.AutoInterval() = %v, want 5m", got)
	}
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no user home directory")
	}
	if got := ExpandHome("~/agents"); got != filepath.Join(home, "agents") {
		t.Fatalf("ExpandHome(~/agents) = %q, want %q", got, filepath.Join(home, "agents"))
	}
	if got := ExpandHome(" /tmp/x "); got != "/tmp/x" {
		t.Fatalf("ExpandHome passthrough = %q, want trimmed input", got)
	}
}

func TestDefaultConfigTemplateIsValidYAML(t *testing.T) {
	var cfg Config
	if err := yaml.Unmarshal([]byte(defaultConfigTemplate()), &cfg); err != nil {
		t.Fatalf("default config template is invalid: %v", err)
	}
}

// TestSaveWritesTheConfigurationAndLoadReadsItBack checks that the
// configuration the desktop saves is the configuration it reads again, that
// the secret never reaches the file, and that the write leaves nothing
// behind: the file is written whole, through a temporary file that is
// renamed over it.
func TestSaveWritesTheConfigurationAndLoadReadsItBack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DEEPSEEK_API_KEY", "super-secret-value")

	cfg := DefaultConfig()
	cfg.Agent.Enabled = true
	cfg.Agent.Provider = "deepseek"
	cfg.Agent.BaseURL = "https://api.deepseek.com/v1"
	cfg.Agent.APIKeyEnv = "DEEPSEEK_API_KEY"
	cfg.Agent.Model = "deepseek-chat"
	cfg.Agent.Timeout = "60s"
	cfg.Agent.MaxTokens = 4096
	cfg.Agent.Session = "research"
	cfg.TDX.Hosts = []string{"124.71.187.122:7709", "122.51.120.217:7709"}

	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !got.Agent.Enabled || got.Agent.Provider != "deepseek" || got.Agent.Model != "deepseek-chat" {
		t.Fatalf("agent = %+v, want what was saved", got.Agent)
	}
	if got.Agent.BaseURL != "https://api.deepseek.com/v1" || got.Agent.APIKeyEnv != "DEEPSEEK_API_KEY" {
		t.Fatalf("agent = %+v, want what was saved", got.Agent)
	}
	if got.Agent.Timeout != "60s" || got.Agent.MaxTokens != 4096 || got.Agent.Session != "research" {
		t.Fatalf("agent = %+v, want what was saved", got.Agent)
	}
	if len(got.TDX.Hosts) != 2 || got.TDX.Hosts[0] != "124.71.187.122:7709" {
		t.Fatalf("hosts = %v, want the two that were saved", got.TDX.Hosts)
	}

	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "base_url: https://api.deepseek.com/v1") {
		t.Fatalf("the file does not hold the configuration: %s", data)
	}
	if strings.Contains(string(data), "super-secret-value") {
		t.Fatal("the secret reached the configuration file")
	}
	entries, err := os.ReadDir(filepath.Dir(ConfigPath()))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("the save left a temporary file behind: %s", entry.Name())
		}
	}
}
