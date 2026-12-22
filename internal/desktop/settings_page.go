package desktop

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// settingsTabs are the themes the configuration is grouped by: the agent
// that answers, the market data it reads, and what the app keeps. One
// tab holds the fields of one theme, so the page shows one group at a
// time instead of one long list of boxes.
var settingsTabs = []string{"Agent", "行情数据", "数据与存储"}

// SettingsPage is 配置: the editable configuration of the app. The agent
// section and the TDX hosts are the user's to change; the database and
// the cache are opened when the app starts, so they are shown and marked
// as needing a restart.
//
// The secret never enters the page: it shows the name of the environment
// variable that holds it, and whether that variable is set. Saving writes
// the file through pkg/config.Save, which writes atomically.
func SettingsPage(svc SettingsService) shell.Page {
	return func(string) {
		view, err := svc.Settings()
		if err != nil {
			ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
				PageHeader("配置", nil)
				ErrorState(err, nil)
			})
			return
		}

		form := newSettingsForm(svc, view)
		// pools 是「默认股票池」能选的池：内置池 + 用户自建池。服务不支持
		// 读目录时退回内置目录。
		pools := ui.NewAsync(func() int { return 0 }, func(ctx context.Context, _ int) ([]MethodPoolOption, error) {
			if poolSvc, ok := svc.(MethodPoolService); ok {
				return poolSvc.MethodPools(ctx)
			}
			return builtinPoolOptions(), nil
		})
		issues := ui.NewSignalFunc[[]ConfigIssue](nil, slices.Equal)
		checked := ui.NewSignal("")
		saving := ui.NewSignal(false)
		// dirty is what the head of the page says: the inputs hold
		// something the configuration the page holds does not.
		dirty := ui.NewSignal(false)
		// checkOpen opens the card of the check result when a check
		// found something, so that the answer to 「检查配置」 is where
		// the button that asked for it is.
		checkOpen := ui.NewSignal(false)
		// tab is the theme the configuration is shown by.
		tab := ui.NewSignal(0)

		// check validates what the user typed, without writing anything.
		check := func() {
			c := ui.Current()
			in := form.input()
			go func() {
				result, err := svc.CheckSettings(in)
				c.Post(func() {
					if err != nil {
						Toast(c, "检查失败："+err.Error(), true)
						return
					}
					checkOpen.Set(true)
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
			in := form.input()
			go func() {
				result, err := svc.SaveSettings(in)
				c.Post(func() {
					saving.Set(false)
					if err != nil {
						Toast(c, "保存失败："+err.Error(), true)
						return
					}
					if len(result.Issues) > 0 {
						checkOpen.Set(true)
						issues.Set(result.Issues)
						Toast(c, fmt.Sprintf("配置有 %d 处需要修正，未保存", len(result.Issues)), true)
						return
					}
					issues.Set(nil)
					checked.Set("")
					form.apply(result.View)
					Toast(c, "配置已保存，重启桌面端后生效", false)
				})
			}()
		}

		// The page fills the window: the head with the save and check
		// buttons and the row of themes stay put, and only the fields
		// under them scroll.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			// The head of the page says whether what the user typed is
			// still what the configuration holds: a save makes the two
			// the same again, and the line says 已保存.
			ui.Watch(func() bool {
				return form.typedInput() != settingsInputOf(form.current.Get())
			}, func(v, _ bool) { dirty.Set(v) })
			// A provider that is chosen brings its endpoint, its key
			// and its model with it: the fields below follow the
			// choice. The provider the page opens with is not a choice,
			// so it fills nothing.
			chosen := form.provider.Peek()
			ui.Watch(func() string { return form.provider.Get() }, func(v, _ string) {
				if v == chosen {
					return
				}
				form.applyProvider(v, chosen)
				chosen = v
			})
			PageHeader("配置", func() string {
				return "配置文件 " + form.current.Get().ConfigPath
			}, func() {
				ui.Text(func() string {
					if dirty.Get() {
						return "有未保存修改"
					}
					return "已保存"
				}).Style(style.Of(
					style.FontSize(shell.FontSizeBody),
					style.FontWeight(style.Bold),
					style.TextColor(func() style.Color {
						if dirty.Get() {
							return shell.StatusAttention
						}
						return shell.StatusOK
					}),
				))
				ui.Button("检查配置").Disabled(func() bool { return saving.Get() }).OnClick(check)
				ui.PrimaryButton("保存配置").Disabled(func() bool { return saving.Get() }).OnClick(save)
			})
			ui.Tabs(tab, settingsTabs...)
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)
				ui.TabPanels(tab,
					func() { settingsAgentPanel(form) },
					func() { settingsMarketPanel(form, pools) },
					func() { settingsStoragePanel(form) },
				)
				// The answer of a check is the detail of a check the
				// user asked for, so the card is closed until one runs.
				collapsibleCard("检查结果", "「检查配置」只做本地校验，不发起网络请求。", checkOpen, func() {
					ui.Show(func() bool { return len(issues.Get()) > 0 }, func() {
						deskTableArea(func() {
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
					})
					ui.Show(func() bool { return checked.Get() != "" }, func() {
						StatusBanner("ok", func() string { return checked.Get() })
					})
				})
			})
		})
	}
}

// settingsForm is the state of the 配置 page: the inputs the user edits,
// the configuration the page shows, and the service that reads and writes
// it. The inputs are shared by the themes, so a value typed in one of
// them is still there when another one is shown.
type settingsForm struct {
	svc SettingsService

	enabled   *ui.Signal[bool]
	streaming *ui.Signal[bool]
	provider  *ui.Signal[string]
	baseURL   *ui.Signal[string]
	model     *ui.Signal[string]
	apiKeyEnv *ui.Signal[string]
	timeout   *ui.Signal[string]
	maxTokens *ui.Signal[string]
	session   *ui.Signal[string]
	hosts     *ui.Signal[string]
	autoSync  *ui.Signal[string]
	// autoRevalidate 是「数据更新后自动重验」这个开关。
	autoRevalidate *ui.Signal[bool]
	// defaultPool 是不声明股票池时用的池。
	defaultPool *ui.Signal[string]

	// current is the configuration the page shows: the one it was built
	// with, then the one a save returned.
	current *ui.Signal[SettingsView]
}

// newSettingsForm is the page's state, built from the configuration it
// shows.
func newSettingsForm(svc SettingsService, view SettingsView) *settingsForm {
	return &settingsForm{
		svc:            svc,
		enabled:        ui.NewSignal(view.AgentEnabled),
		streaming:      ui.NewSignal(view.Streaming),
		provider:       ui.NewSignal(view.Provider),
		baseURL:        ui.NewSignal(view.BaseURL),
		model:          ui.NewSignal(view.Model),
		apiKeyEnv:      ui.NewSignal(view.APIKeyEnv),
		timeout:        ui.NewSignal(view.Timeout),
		maxTokens:      ui.NewSignal(view.MaxTokens),
		session:        ui.NewSignal(view.Session),
		hosts:          ui.NewSignal(view.TDXHosts),
		autoSync:       ui.NewSignal(view.AutoSyncMinutes),
		autoRevalidate: ui.NewSignal(view.AutoRevalidateMethods),
		defaultPool:    ui.NewSignal(view.DefaultPool),
		current:        ui.NewSignal(view),
	}
}

// input is what the user typed, read when the page acts on it.
func (f *settingsForm) input() SettingsInput {
	return SettingsInput{
		AgentEnabled:          f.enabled.Peek(),
		Provider:              f.provider.Peek(),
		BaseURL:               f.baseURL.Peek(),
		Model:                 f.model.Peek(),
		APIKeyEnv:             f.apiKeyEnv.Peek(),
		Timeout:               f.timeout.Peek(),
		MaxTokens:             f.maxTokens.Peek(),
		Streaming:             f.streaming.Peek(),
		Session:               f.session.Peek(),
		TDXHosts:              f.hosts.Peek(),
		AutoSyncMinutes:       f.autoSync.Peek(),
		AutoRevalidateMethods: f.autoRevalidate.Peek(),
		DefaultPool:           f.defaultPool.Peek(),
	}
}

// typedInput is the same, read the way a binding reads it: the watch on
// the head of the page follows every edit through it.
func (f *settingsForm) typedInput() SettingsInput {
	return SettingsInput{
		AgentEnabled:          f.enabled.Get(),
		Provider:              f.provider.Get(),
		BaseURL:               f.baseURL.Get(),
		Model:                 f.model.Get(),
		APIKeyEnv:             f.apiKeyEnv.Get(),
		Timeout:               f.timeout.Get(),
		MaxTokens:             f.maxTokens.Get(),
		Streaming:             f.streaming.Get(),
		Session:               f.session.Get(),
		TDXHosts:              f.hosts.Get(),
		AutoSyncMinutes:       f.autoSync.Get(),
		AutoRevalidateMethods: f.autoRevalidate.Get(),
		DefaultPool:           f.defaultPool.Get(),
	}
}

// apply makes what the page shows the configuration a save returned, so
// the read-only rows and the key state do not keep the values of the
// page's first build.
func (f *settingsForm) apply(v SettingsView) {
	f.current.Set(v)
	f.enabled.Set(v.AgentEnabled)
	f.streaming.Set(v.Streaming)
	f.provider.Set(v.Provider)
	f.baseURL.Set(v.BaseURL)
	f.model.Set(v.Model)
	f.apiKeyEnv.Set(v.APIKeyEnv)
	f.timeout.Set(v.Timeout)
	f.maxTokens.Set(v.MaxTokens)
	f.session.Set(v.Session)
	f.autoSync.Set(v.AutoSyncMinutes)
	f.autoRevalidate.Set(v.AutoRevalidateMethods)
	f.defaultPool.Set(v.DefaultPool)

	f.hosts.Set(v.TDXHosts)
}

// settingsAgentPanel is the Agent theme: the model the agent talks to,
// and the way it is asked. Every field says what it is for, so that a
// user who opens the page for the first time knows what to fill in.
func settingsAgentPanel(f *settingsForm) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(16))).Children(func() {
		SectionCard("模型接入", "Agent 通过一个 OpenAI 兼容的接口调用大模型。", func() {
			ui.Form(func() {
				ui.Field("启用 Agent", func() {
					ui.Switch(f.enabled, "")
				}).Description("关闭时桌面端不调用任何 Agent：研究、范式沉淀与问答都不可用。")
				ui.Field("Provider", func() {
					ui.SelectNamed(f.provider, f.providerChoices, agentProviderName)
				}).Description("模型服务商：选一个就把端点、密钥环境变量和常用模型一起填好；自己的服务可以在下面填端点。")
				ui.Field("Base URL", func() {
					ui.Autocomplete(f.baseURL, baseURLSuggestions, ui.AutocompleteOptions{OpenOnClick: true}).
						Placeholder("https://api.deepseek.com/v1")
				}).Description("OpenAI 兼容接口地址，需要以 http:// 或 https:// 开头；下拉里是已知端点，代理地址可以自己填。")
				ui.Field("模型", func() {
					ui.Autocomplete(f.model, f.modelSuggestions, ui.AutocompleteOptions{OpenOnClick: true}).
						Placeholder("deepseek-chat")
				}).Description("要调用的模型名，由服务商给出；下拉里是该服务商的常用模型。")
				ui.Field("API Key 环境变量", func() {
					ui.Autocomplete(f.apiKeyEnv, keyEnvSuggestions, ui.AutocompleteOptions{OpenOnClick: true}).
						Placeholder("DEEPSEEK_API_KEY")
				}).Description(func() string {
					env := f.apiKeyEnv.Get()
					hint := "只填环境变量的名字（如 DEEPSEEK_API_KEY），密钥本身由系统环境提供，不写进配置文件。"
					if p, ok := agentProviderOf(f.provider.Get()); ok && p.local {
						hint = "本地端点没有真实密钥，但适配层要求这个环境变量非空，填任意值即可。"
					}
					return hint + apiKeyStateText(env, f.svc.KeyPresent(env))
				})
			})
		})
		SectionCard("请求与会话", "一次请求怎么发，对话怎么接着说。", func() {
			ui.Form(func() {
				ui.Field("流式输出", func() {
					ui.Switch(f.streaming, "")
				}).Description("边生成边返回，回答逐段出现，不用等全部生成完。")
				ui.Field("请求超时", func() {
					ui.Autocomplete(f.timeout, timeoutSuggestions, ui.AutocompleteOptions{OpenOnClick: true}).
						Placeholder("60s")
				}).Description("一次请求最多等待多久；下拉里是常用时长，也可以自己填 90s 这样的写法，留空用适配器的默认。")
				ui.Field("最大 Token", func() {
					ui.Autocomplete(f.maxTokens, maxTokenSuggestions, ui.AutocompleteOptions{OpenOnClick: true}).
						Placeholder("4096")
				}).Description("一次回答的 token 上限；下拉里是常用上限，留空用适配器的默认。")
				ui.Field("会话", func() {
					ui.TextInput(f.session).Placeholder("留空用默认会话")
				}).Description("会话名，用来延续上一次的上下文；留空用默认会话。")
			})
		})
	})
}

// settingsMarketPanel is the market data theme: where the quotes come
// from, and how often the app keeps them fresh on its own.
func settingsMarketPanel(f *settingsForm, pools *ui.Async[[]MethodPoolOption]) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(16))).Children(func() {
		SectionCard("通达信主机", "行情来自通达信服务器；多个主机用逗号分隔，留空使用内置默认地址。", func() {
			ui.Form(func() {
				ui.Field("主机", func() {
					ui.Autocomplete(f.hosts, hostSuggestions, ui.AutocompleteOptions{OpenOnClick: true}).
						Placeholder("124.71.187.122:7709, 122.51.120.217:7709")
				}).Description("通达信行情服务器的地址，形如 ip:端口；下拉里是内置的主机，多个用逗号分隔，留空用内置的主机列表。")
			})
		})
		SectionCard("默认股票池", "方法没有声明股票池时用它；每个方法也可以在向导里挑自己的池。", func() {
			ui.Form(func() {
				ui.Field("默认股票池", func() {
					methodPoolPicker(pools, f.defaultPool)
				}).Description("默认池是「全市场可交易」：除 ST、停牌、退市、上市不满 60 天的 A 股。换成一个更窄的池，新方法默认就在那个池里选股和验证。")
			})
		})
		SectionCard("自动同步", "桌面端开着的时候，自己把关注的数据保持新鲜。", func() {
			ui.Form(func() {
				ui.Field("同步间隔", func() {
					ui.TextInput(f.autoSync).Placeholder("5")
				}).Description("交易时段（09:15–15:15，工作日）内每隔多少分钟同步一次自选股与持仓的日线，单位分钟；留空用默认的 5 分钟。顶栏「刷新数据」不受此限制，随时可以手动刷新全市场。")
				ui.Field("数据更新后自动重验", func() {
					ui.Switch(f.autoRevalidate, "")
				}).Description("打开后，全市场数据更新完就用新数据把方法库里每个方法重新验证一遍：证据按新数据重算，方法的「在用/未通过验证」状态跟着变。重验是一次全池回测，代价不小，所以默认关闭；打开后每次全市场数据更新都会触发。")
			})
		})
	})
}

// settingsStoragePanel is the storage theme: what the app keeps, and
// where it keeps it.
func settingsStoragePanel(f *settingsForm) {
	SectionCard("只读配置", "数据库与缓存在应用启动时打开，修改需重启桌面端。", func() {
		deskTableArea(func() {
			DeskTable(DeskTableOptions{
				Columns: []PageColumn{{"key", "配置项"}, {"value", "值"}, {"note", "说明"}},
				Rows: func() []PageRow {
					cfg := f.current.Get()
					return []PageRow{
						pageRow(map[string]string{"key": "数据库驱动", "value": cfg.DatabaseDriver, "note": ""}),
						pageRow(map[string]string{"key": "数据库文件", "value": cfg.DatabaseDSN, "note": "修改需重启"}),
						pageRow(map[string]string{"key": "缓存后端", "value": cfg.CacheBackend, "note": ""}),
						pageRow(map[string]string{"key": "缓存目录", "value": cfg.CacheDir, "note": "修改需重启"}),
					}
				},
				EmptyTitle: "没有只读配置",
			})
		})
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Button("打开数据目录").OnClick(func() {
				if err := openDataDir(f.current.Get().CacheDir); err != nil {
					Toast(ui.Current(), "打开数据目录失败："+err.Error(), true)
				}
			})
			ui.Text("数据目录里放着数据库与缓存文件。").Style(shellMutedText)
		})
	})
}

// settingsInputOf is the configuration as the inputs of the page hold
// it: the fields the user may change, in the shape they are compared in.
// The read-only ones are not among them, because what the user types
// cannot change them.
func settingsInputOf(v SettingsView) SettingsInput {
	return SettingsInput{
		AgentEnabled:          v.AgentEnabled,
		Provider:              v.Provider,
		BaseURL:               v.BaseURL,
		Model:                 v.Model,
		APIKeyEnv:             v.APIKeyEnv,
		Timeout:               v.Timeout,
		MaxTokens:             v.MaxTokens,
		Streaming:             v.Streaming,
		Session:               v.Session,
		TDXHosts:              v.TDXHosts,
		AutoSyncMinutes:       v.AutoSyncMinutes,
		AutoRevalidateMethods: v.AutoRevalidateMethods,
		DefaultPool:           v.DefaultPool,
	}
}

// apiKeyStateText says what the page may say about the secret: the name
// of the environment variable that holds it, and whether it is set. The
// name is the one in the input and the state is read for it, so renaming
// the variable updates the line. The value of the secret is never shown.
func apiKeyStateText(env string, present bool) string {
	env = strings.TrimSpace(env)
	if env == "" {
		return "当前未填写环境变量名。"
	}
	if present {
		return "当前 " + env + "：已设置。"
	}
	return "当前 " + env + "：未设置。"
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
