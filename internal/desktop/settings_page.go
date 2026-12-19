package desktop

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// SettingsPage is 配置: the editable configuration of the app. The agent
// section and the TDX hosts are the user's to change; the database and the
// cache are opened when the app starts, so they are shown and marked as
// needing a restart.
//
// The secret never enters the page: it shows the name of the environment
// variable that holds it, and whether that variable is set. Saving writes
// the file through pkg/config.Save, which writes atomically.
func SettingsPage(svc SettingsService) shell.Page {
	return func(string) {
		view, err := svc.Settings()
		if err != nil {
			ui.Column().Style(shellPageStyle).Children(func() {
				PageHeader("配置", nil)
				ErrorState(err, nil)
			})
			return
		}

		enabled := ui.NewSignal(view.AgentEnabled)
		provider := ui.NewSignal(view.Provider)
		baseURL := ui.NewSignal(view.BaseURL)
		model := ui.NewSignal(view.Model)
		apiKeyEnv := ui.NewSignal(view.APIKeyEnv)
		timeout := ui.NewSignal(view.Timeout)
		maxTokens := ui.NewSignal(view.MaxTokens)
		streaming := ui.NewSignal(view.Streaming)
		session := ui.NewSignal(view.Session)
		hosts := ui.NewSignal(view.TDXHosts)
		issues := ui.NewSignalFunc[[]ConfigIssue](nil, slices.Equal)
		checked := ui.NewSignal("")
		saving := ui.NewSignal(false)
		// current is the configuration the page shows: the one it was built
		// with, then the one a save returned.
		current := ui.NewSignal(view)

		// applyView makes what the page shows the configuration a save
		// returned, so the read-only rows and the key state do not keep the
		// values of the page's first build.
		applyView := func(v SettingsView) {
			current.Set(v)
			enabled.Set(v.AgentEnabled)
			provider.Set(v.Provider)
			baseURL.Set(v.BaseURL)
			model.Set(v.Model)
			apiKeyEnv.Set(v.APIKeyEnv)
			timeout.Set(v.Timeout)
			maxTokens.Set(v.MaxTokens)
			streaming.Set(v.Streaming)
			session.Set(v.Session)
			hosts.Set(v.TDXHosts)
		}

		// input is what the user typed, read when the page acts on it.
		input := func() SettingsInput {
			return SettingsInput{
				AgentEnabled: enabled.Peek(),
				Provider:     provider.Peek(),
				BaseURL:      baseURL.Peek(),
				Model:        model.Peek(),
				APIKeyEnv:    apiKeyEnv.Peek(),
				Timeout:      timeout.Peek(),
				MaxTokens:    maxTokens.Peek(),
				Streaming:    streaming.Peek(),
				Session:      session.Peek(),
				TDXHosts:     hosts.Peek(),
			}
		}
		// check validates what the user typed, without writing anything.
		check := func() {
			c := ui.Current()
			in := input()
			go func() {
				result, err := svc.CheckSettings(in)
				c.Post(func() {
					if err != nil {
						Toast(c, "检查失败："+err.Error(), true)
						return
					}
					issues.Set(result.Issues)
					if len(result.Issues) == 0 {
						checked.Set("检查通过：配置可以用")
						return
					}
					checked.Set("")
				})
			}()
		}
		// save writes what the user typed into the configuration file.
		save := func() {
			c := ui.Current()
			saving.Set(true)
			in := input()
			go func() {
				result, err := svc.SaveSettings(in)
				c.Post(func() {
					saving.Set(false)
					if err != nil {
						Toast(c, "保存失败："+err.Error(), true)
						return
					}
					if len(result.Issues) > 0 {
						issues.Set(result.Issues)
						Toast(c, fmt.Sprintf("配置有 %d 处需要修正，未保存", len(result.Issues)), true)
						return
					}
					issues.Set(nil)
					checked.Set("")
					applyView(result.View)
					Toast(c, "配置已保存，重启桌面端后生效", false)
				})
			}()
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			PageHeader("配置", func() string {
				return "配置文件 " + current.Get().ConfigPath
			}, func() {
				ui.Button("检查配置").Disabled(func() bool { return saving.Get() }).OnClick(check)
				ui.PrimaryButton("保存配置").Disabled(func() bool { return saving.Get() }).OnClick(save)
			})
			OfflineBanner(svc)
			SectionCard("Agent", "密钥不写进配置：这里只填环境变量名，密钥由系统环境提供。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
					ui.Switch(enabled, "启用 Agent")
					ui.Switch(streaming, "流式输出")
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.TextInput(provider).Placeholder("deepseek").Label("Provider")
					ui.TextInput(model).Placeholder("deepseek-chat").Label("模型")
				})
				ui.TextInput(baseURL).Placeholder("https://api.deepseek.com/v1").Label("Base URL")
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.TextInput(apiKeyEnv).Placeholder("DEEPSEEK_API_KEY").Label("API Key 环境变量")
					ui.TextInput(timeout).Placeholder("60s").Label("请求超时")
					ui.TextInput(maxTokens).Placeholder("4096").Label("最大 Token")
				})
				ui.TextInput(session).Placeholder("留空用默认会话").Label("会话")
				ui.Text(func() string {
					env := apiKeyEnv.Get()
					return apiKeyStateText(env, svc.KeyPresent(env))
				}).Style(shellMutedText)
			})
			SectionCard("TDX 主机", "多个主机用逗号分隔；留空使用内置默认地址。", func() {
				ui.TextInput(hosts).Placeholder("124.71.187.122:7709, 122.51.120.217:7709").Label("主机")
			})
			SectionCard("只读配置", "数据库与缓存在应用启动时打开，修改需重启桌面端。", func() {
				DeskTable(DeskTableOptions{
					Columns: []PageColumn{{"key", "配置项"}, {"value", "值"}, {"note", "说明"}},
					Rows: func() []PageRow {
						cfg := current.Get()
						return []PageRow{
							pageRow(map[string]string{"key": "数据库驱动", "value": cfg.DatabaseDriver, "note": ""}),
							pageRow(map[string]string{"key": "数据库文件", "value": cfg.DatabaseDSN, "note": "修改需重启"}),
							pageRow(map[string]string{"key": "缓存后端", "value": cfg.CacheBackend, "note": ""}),
							pageRow(map[string]string{"key": "缓存目录", "value": cfg.CacheDir, "note": "修改需重启"}),
						}
					},
					EmptyTitle: "没有只读配置",
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.Button("打开数据目录").OnClick(func() {
						if err := openDataDir(current.Get().CacheDir); err != nil {
							Toast(ui.Current(), "打开数据目录失败："+err.Error(), true)
						}
					})
					ui.Text("数据目录里放着数据库与缓存文件。").Style(shellMutedText)
				})
			})
			SectionCard("检查结果", "「检查配置」只做本地校验，不发起网络请求。", func() {
				ui.Show(func() bool { return len(issues.Get()) > 0 }, func() {
					DeskTable(DeskTableOptions{
						Columns: []PageColumn{{"field", "配置项"}, {"message", "问题"}},
						Rows: func() []PageRow {
							out := make([]PageRow, 0, len(issues.Get()))
							for _, issue := range issues.Get() {
								out = append(out, pageRow(map[string]string{"field": issue.Field, "message": issue.Message}))
							}
							return out
						},
						EmptyTitle: "没有问题",
					})
				})
				ui.Show(func() bool { return checked.Get() != "" }, func() {
					StatusBanner("ok", func() string { return checked.Get() })
				})
			})
		})
	}
}

// apiKeyStateText says what the page may say about the secret: the name of
// the environment variable that holds it, and whether it is set. The name is
// the one in the input and the state is read for it, so renaming the variable
// updates the line. The value of the secret is never shown.
func apiKeyStateText(env string, present bool) string {
	env = strings.TrimSpace(env)
	if env == "" {
		return "API Key 环境变量：未填写（密钥不写入配置）"
	}
	if present {
		return "API Key 环境变量 " + env + "：已设置"
	}
	return "API Key 环境变量 " + env + "：未设置"
}

// openDataDir opens the data directory of the app with the system. It never
// panics the page: a desktop that cannot open it says so.
func openDataDir(path string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	if strings.TrimSpace(path) == "" {
		path = config.HomeDir()
	}
	return mygo.Shell.OpenPath(path)
}
