package desktop

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/sjzsdu/tongstock/internal/agentservice"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// SettingsService is what the 配置 page reads and writes.
type SettingsService interface {
	// Settings is the configuration as the page shows it.
	Settings() (SettingsView, error)
	// KeyPresent says whether the named environment variable holds a value.
	// The page asks it while the user types the variable's name, so the key
	// state it shows is the state of the variable named now.
	KeyPresent(env string) bool
	// CheckSettings validates what the user typed, without saving it.
	CheckSettings(in SettingsInput) (SettingsResult, error)
	// SaveSettings writes what the user typed into the configuration file.
	SaveSettings(in SettingsInput) (SettingsResult, error)
}

// SettingsResult is what a check or a save says when it ends: the problems
// that were found, and the configuration as it is now.
type SettingsResult struct {
	View   SettingsView  `json:"view"`
	Issues []ConfigIssue `json:"issues"`
	Saved  bool          `json:"saved"`
}

// settingsMu guards the configuration the desktop reads and writes: the page
// reads it while a save writes the file.
var settingsMu sync.Mutex

// Settings returns the configuration as the page shows it: what is in the
// configuration file, with the secret reduced to the name of the environment
// variable that holds it and whether that variable is set.
func (f *Facade) Settings() (SettingsView, error) {
	cfg := f.editableConfig()
	if cfg == nil {
		return SettingsView{}, fmt.Errorf("配置不可用")
	}
	return settingsView(cfg), nil
}

// KeyPresent says whether the named environment variable holds a value. It
// answers with a boolean only: the secret itself never leaves the process
// through this call, and it is never part of an error or a log line.
func (f *Facade) KeyPresent(env string) bool {
	return os.Getenv(strings.TrimSpace(env)) != ""
}

// CheckSettings validates what the user typed, without saving it: every
// problem is said in Chinese. The agent service is opened the way the app
// opens it, which is local work — it validates the endpoint and the
// environment variable, and sends no request.
func (f *Facade) CheckSettings(in SettingsInput) (SettingsResult, error) {
	cfg := f.editableConfig()
	if cfg == nil {
		return SettingsResult{}, fmt.Errorf("配置不可用")
	}
	result := SettingsResult{View: settingsView(cfg)}
	result.Issues = settingsIssues(in)
	next, err := settingsConfig(cfg, in)
	if err != nil {
		result.Issues = append(result.Issues, ConfigIssue{Message: err.Error()})
		return result, nil
	}
	result.Issues = append(result.Issues, f.agentIssues(next.Agent)...)
	return result, nil
}

// SaveSettings writes what the user typed into the configuration file. The
// write goes through pkg/config.Save, which writes atomically, and the
// secret is never part of it: only the name of the environment variable that
// holds it. A configuration that does not pass the validation is not
// written.
func (f *Facade) SaveSettings(in SettingsInput) (SettingsResult, error) {
	cfg := f.editableConfig()
	if cfg == nil {
		return SettingsResult{}, fmt.Errorf("配置不可用")
	}
	result := SettingsResult{View: settingsView(cfg)}
	result.Issues = settingsIssues(in)
	if len(result.Issues) > 0 {
		return result, nil
	}
	next, err := settingsConfig(cfg, in)
	if err != nil {
		return result, err
	}
	if err := config.Save(next); err != nil {
		return result, fmt.Errorf("保存配置失败: %w", err)
	}
	result.View = settingsView(next)
	result.Saved = true
	return result, nil
}

// editableConfig is the configuration the desktop edits: the file first, so
// that a change made outside the app is seen, and the running one when the
// file cannot be read.
func (f *Facade) editableConfig() *config.Config {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if cfg, err := config.Load(); err == nil && cfg != nil {
		return cfg
	}
	return f.cfg
}

// agentIssues opens the agent service the way the app opens it and says what
// is wrong with the agent section. Opening the service is local work: it
// validates the endpoint and the environment variable, and sends nothing.
func (f *Facade) agentIssues(agent config.AgentConfig) []ConfigIssue {
	if !agent.Enabled {
		return nil
	}
	if _, err := agentservice.Open(agent, agentservice.Options{}); err != nil {
		return []ConfigIssue{{Field: "agent", Message: agentIssueText(err)}}
	}
	return nil
}

// agentIssueText says what the agent service refused, in Chinese. The error
// of the service names the environment variable, never its value.
func agentIssueText(err error) string {
	text := err.Error()
	switch {
	case errors.Is(err, agentservice.ErrDisabled):
		return "Agent 未启用"
	case strings.Contains(text, "is not set or empty"):
		return "API Key 环境变量未设置或为空：请在系统环境中导出它，密钥不写入配置文件"
	case strings.Contains(text, "BaseURL is required"):
		return "Agent Base URL 未填写：启用 Agent 时必须填写 OpenAI 兼容端点地址"
	case strings.Contains(text, "not a valid absolute URL"):
		return "Agent Base URL 不是合法的绝对地址（需要以 http:// 或 https:// 开头）"
	case strings.Contains(text, "APIKeyEnv is required"):
		return "API Key 环境变量名未填写：密钥本身不写进配置，只写环境变量名"
	case strings.Contains(text, "Config.Model is required"), strings.Contains(text, "agent.model is required"):
		return "Agent 模型未填写：启用 Agent 时必须填写模型名"
	}
	return "Agent 配置无法启用：" + text
}
