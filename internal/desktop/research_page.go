package desktop

// The AI research workbench page. It reads everything from ResearchService:
// the configuration gate, the history list, one saved result and the progress
// of a running task. The page never assembles a finding of its own — the
// sources, conflicts, variants and handoffs it draws are the verified fields
// of methodresearch.ResearchResult.
//
// The page is built around three questions a reader asks: what did this run
// find, what does it stand on, and what is it waiting for. The header answers
// the first, the fact line and the tabs answer the second, the stepper
// answers the third.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/methodresearch"
)

// ResearchService is what the AI research workbench reads and runs.
// *Facade implements it; headless tests use an in-memory fake.
type ResearchService interface {
	ResearchConfig() ResearchConfig
	RunResearch(ctx context.Context, in ResearchInput) (<-chan ResearchProgress, error)
	CancelResearch()
	ListResearch(ctx context.Context) ([]ResearchSummary, error)
	ResearchDetail(ctx context.Context, id string) (*methodresearch.ResearchResult, error)
}

// ResearchOpener opens a cited source outside the app. *Facade implements it
// through mygo's shell; a test fake records the URLs.
type ResearchOpener interface {
	OpenResearchSource(url string) error
}

// MountResearchPages mounts the AI research workbench routes of the shell.
func MountResearchPages(sh *shell.Shell, svc any) {
	page := researchPage(svc, sh.Navigate)
	sh.Register(shell.RouteResearch, page)
	sh.Register(shell.RouteResearchDetail, page)
}

// ResearchPage is the AI research workbench without a route to go to: the
// mounted page, for tests and for a host that has no router.
func ResearchPage(svc any) shell.Page { return researchPage(svc, nil) }

// researchPage makes the page. The code the shell passes is the ID of
// the saved result the route names, "" for the new-research route.
func researchPage(svc any, navigate func(string)) shell.Page {
	return func(code string) {
		service, ok := svc.(ResearchService)
		if !ok {
			ui.Column().Style(shellPageStyle).Children(func() {
				PageHeader("AI 研究工作台", nil)
				noteCard("研究工作台不可用：当前服务没有提供研究能力。")
			})
			return
		}
		opener, _ := svc.(ResearchOpener)
		cfg := service.ResearchConfig()

		selected := ui.NewSignal(strings.TrimSpace(code))
		historyRev := ui.NewSignal(0)
		detailRev := ui.NewSignal(0)
		running := ui.NewSignal(false)
		newOpen := ui.NewSignal(false)
		stage := ui.NewSignal("")
		stageNote := ui.NewSignal("")
		elapsed := ui.NewSignal(int64(0))
		lastResult := ui.NewSignal[*methodresearch.ResearchResult](nil)
		formErr := ui.NewSignal("")
		runErr := ui.NewSignal("")
		notice := ui.NewSignal("")
		resultTab := ui.NewSignal(0)

		// The form asks the question in the user's words; the index of
		// the segmented control is converted to the domain's InputKind
		// when a run starts.
		kindIndex := ui.NewSignal(researchKindNameIndex)
		value := ui.NewSignal("")
		stockCode := ui.NewSignal("")
		model := ui.NewSignal("")
		advancedOpen := ui.NewSignal(false)

		goTo := func(path string) {
			if navigate != nil {
				navigate(path)
			}
		}
		openSettings := func() { goTo(shell.RouteSettings) }
		openResult := func(id string) {
			if strings.TrimSpace(id) == "" {
				return
			}
			selected.Set(id)
			detailRev.Update(func(n int) int { return n + 1 })
			goTo("/research/" + id)
		}
		newResearch := func() {
			selected.Set("")
			lastResult.Set(nil)
			formErr.Set("")
			runErr.Set("")
			notice.Set("")
			stage.Set("")
			stageNote.Set("")
			// A new run starts from a clean form: a value left in the
			// input from a cancelled run is never silently submitted.
			kindIndex.Set(researchKindNameIndex)
			value.Set("")
			stockCode.Set("")
			model.Set("")
			advancedOpen.Set(false)
			goTo(shell.RouteResearch)
		}
		// askNewResearch is the way a reader starts a run: the page
		// goes back to its empty state and the dialog that sets a run
		// up opens over it.
		askNewResearch := func() {
			newResearch()
			newOpen.Set(true)
		}
		refresh := func() {
			historyRev.Update(func(n int) int { return n + 1 })
			detailRev.Update(func(n int) int { return n + 1 })
		}

		start := func() {
			if running.Peek() || !cfg.Available {
				return
			}
			kind := researchKindOf(kindIndex.Peek())
			in := ResearchInput{Kind: kind, Value: strings.TrimSpace(value.Peek()), StockCode: strings.TrimSpace(stockCode.Peek()), Model: strings.TrimSpace(model.Peek())}
			if in.Value == "" {
				formErr.Set("请输入要研究的方法名称、URL 或文本描述")
				return
			}
			progress, err := service.RunResearch(context.Background(), in)
			if err != nil {
				// The run never started: the dialog closes so that the
				// reader reads the reason instead of the empty form.
				newOpen.Set(false)
				runErr.Set(err.Error())
				return
			}
			formErr.Set("")
			runErr.Set("")
			notice.Set("")
			lastResult.Set(nil)
			selected.Set("")
			resultTab.Set(0)
			stage.Set(ResearchStagePrepare)
			stageNote.Set("正在提交研究任务…")
			elapsed.Set(0)
			running.Set(true)
			// The run has the page now: the dialog that set it up
			// closes, so the running card is what the user reads.
			newOpen.Set(false)

			startedAt := time.Now()
			c := ui.Current()
			go func() {
				ticker := time.NewTicker(time.Second)
				defer ticker.Stop()
				// finished says whether the run reported a Done event: a
				// channel that closes without one ended for a reason the
				// page has to name itself.
				finished := false
				for {
					select {
					case update, open := <-progress:
						if !open {
							c.Post(func() {
								running.Set(false)
								if !finished {
									notice.Set(researchEndedText(stage.Peek()))
								}
							})
							return
						}
						p := update
						if p.Done {
							finished = true
						}
						c.Post(func() {
							stage.Set(p.Stage)
							stageNote.Set(p.Message)
							elapsed.Set(int64(p.Elapsed / time.Second))
							if !p.Done {
								return
							}
							running.Set(false)
							switch {
							case p.Result != nil:
								lastResult.Set(p.Result)
								notice.Set("研究完成，结果已保存")
								refresh()
							case p.Canceled:
								notice.Set("研究已取消，未保存结果")
							case p.Err != "":
								runErr.Set(p.Message)
							}
						})
					case <-ticker.C:
						c.Post(func() {
							if running.Peek() {
								elapsed.Set(int64(time.Since(startedAt) / time.Second))
							}
						})
					}
				}
			}()
		}
		cancel := func() {
			service.CancelResearch()
			notice.Set("正在取消研究…")
		}
		// useURL is the way out of a run that found no source: the
		// reader gives a page instead of a name, and the pipeline reads
		// that page for real.
		useURL := func() {
			kindIndex.Set(researchKindURLIndex)
			value.Set("")
			formErr.Set("")
			newOpen.Set(true)
		}
		copyJSON := func(r *methodresearch.ResearchResult) {
			payload, err := json.MarshalIndent(r, "", "  ")
			if err != nil {
				notice.Set("结果序列化失败：" + err.Error())
				return
			}
			ui.Current().WriteClipboard(string(payload))
			notice.Set("已复制结果 JSON")
		}

		// statusBadge is the status pill: complete / conflict /
		// insufficient, or failed for a run that produced no result.
		statusBadge := func(label string) {
			fill, text := researchStatusColors(label)
			ui.Badge(label).Style(style.Of(
				style.Background(fill),
				style.TextColor(text),
				style.FontSize(shell.FontLabel),
				style.FontWeight(style.Bold),
			))
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			followData(refresh)
			PageHeader("AI 研究工作台",
				func() string {
					return "从可追溯来源提取规则，核验冲突后编译成可验证的方法变体"
				},
				func() {
					ui.PrimaryButton("新建研究").OnClick(askNewResearch)
				},
			)

			if !cfg.Available {
				configGateCard(cfg, openSettings)
			}
			if cfg.Offline {
				StatusBanner("attention", func() string {
					return "当前离线（缓存模式）：AI 研究需要联网，联网后请重启桌面端。"
				})
			}

			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
				style.Align(style.Stretch),
			)).Children(func() {
				// Left: the history of saved results.
				ui.Column().Style(style.Of(
					style.Width(340),
					style.Height(style.Fill),
					style.MinWidth(0),
					style.MinHeight(0),
					style.Gap(8),
				)).Children(func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
						ui.Text("研究历史").Style(shellSectionTitle)
						ui.Spacer()
						// The one way to start a run lives in the
						// page header; the list only reads and opens.
						ui.Text("新的结果会自动存到这里").Style(shellMutedText)
					})
					ui.Column().Style(style.Of(shellCardStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
						ui.Errored(func(err error, reset func()) {
							ErrorState(err, reset)
						}, func() {
							ui.Loading(func() {
								LoadingRows(3)
							}, func() {
								history := ui.NewAsync(func() int { return historyRev.Get() }, func(ctx context.Context, _ int) ([]ResearchSummary, error) {
									return service.ListResearch(ctx)
								})
								ui.Show(func() bool { return len(history.Get()) == 0 }, func() {
									EmptyState("还没有研究记录", "发起研究后，带引用的结果会保存在这里。", nil)
								})
								ui.Show(func() bool { return len(history.Get()) > 0 }, func() {
									ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.Gap(4))).Children(func() {
										ui.For(func() []ResearchSummary { return history.Get() },
											func(s ResearchSummary) string { return s.ID },
											func(s ResearchSummary) {
												row := ui.Column().Style(style.Of(
													style.Width(style.Fill),
													style.Gap(2),
													style.Padding(8, 8),
													style.Radius(6),
													style.Cursor(style.CursorPointer),
												))
												if selected.Get() == s.ID {
													row = row.Style(style.Background(style.Hex("#1e293b")))
												}
												row.OnClick(func() { openResult(s.ID) }).Children(func() {
													ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(6), style.Align(style.Center))).Children(func() {
														ui.Text(researchRowTitle(s)).Style(style.Of(
															style.FontSize(shell.FontBody),
															style.TextColor(shell.Text),
															style.SingleLine(true),
															style.Width(170),
														)).Tooltip(researchRowTitle(s))
														ui.Spacer()
														statusBadge(s.Status)
													})
													ui.Text(researchRowMeta(s)).Style(style.Of(
														style.FontSize(shell.FontMuted),
														style.TextColor(shell.TextMuted),
														style.SingleLine(true),
													)).Tooltip(researchRowMeta(s))
												})
											})
									})
								})
							})
						})
					})
				})

				// Right: the form, the running task, or one result.
				ui.Column().Style(style.Of(
					style.Grow(1),
					style.Width(style.Fill),
					style.MinWidth(0),
					style.MinHeight(0),
					style.Gap(12),
				)).Children(func() {
					ui.Show(func() bool { return selected.Get() != "" }, func() {
						ui.Errored(func(err error, reset func()) {
							ui.Column().Style(shellCardStyle).Children(func() {
								ErrorState(err, reset)
								ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(func() {
									ui.Button("返回新建").OnClick(askNewResearch)
								})
							})
						}, func() {
							ui.Loading(func() {
								LoadingRows(3)
							}, func() {
								type detailKey struct {
									ID  string
									Rev int
								}
								detail := ui.NewAsync(func() detailKey {
									return detailKey{ID: selected.Get(), Rev: detailRev.Get()}
								}, func(ctx context.Context, key detailKey) (*methodresearch.ResearchResult, error) {
									return service.ResearchDetail(ctx, key.ID)
								})
								ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
									// Rebuild on a new result instead of
									// letting the old one stay.
									ui.DynamicOn(func() string { return detail.Get().ResearchID }, func(string) {
										researchResultCard(detail.Get(), resultTab, opener, statusBadge, copyJSON, notice)
									})
								})
							})
						})
					})

					ui.Show(func() bool { return selected.Get() == "" }, func() {
						ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(12))).Children(func() {
							// Nothing has run yet: the form that sets
							// a run up lives in a dialog, so the page
							// offers the way to it and keeps its
							// room for the results.
							ui.Show(func() bool {
								return !running.Get() && lastResult.Get() == nil && runErr.Get() == ""
							}, func() {
								researchStartCard()
							})

							ui.Show(func() bool { return running.Get() }, func() {
								researchRunCard(stage.Get, stageNote.Get, elapsed.Get, cancel)
							})

							ui.Show(func() bool { return !running.Get() && lastResult.Get() != nil }, func() {
								ui.DynamicOn(func() string { return lastResult.Get().ResearchID }, func(string) {
									researchResultCard(lastResult.Get(), resultTab, opener, statusBadge, copyJSON, notice)
								})
							})

							ui.Show(func() bool { return runErr.Get() != "" && !running.Get() }, func() {
								researchErrorCard(runErr.Get, start, askNewResearch, useURL)
							})
						})
					})

					ui.Show(func() bool { return notice.Get() != "" }, func() {
						ui.Text(func() string { return notice.Get() }).Style(shellMutedText)
					})
				})
			})

			// Setting a run up happens in a dialog over the page, so
			// the history and the results keep the room they have.
			researchFormDialog(newOpen, cfg, running, researchForm{
				kind: kindIndex, value: value, stockCode: stockCode,
				model: model, advanced: advancedOpen, err: formErr,
			}, start)
		})
	}
}

// configGateCard is the gate a page without a usable model shows: why a run
// cannot start and the way to the settings page.
func configGateCard(cfg ResearchConfig, openSettings func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Text("需要先配置模型").Style(style.Of(shellSectionTitle, style.TextColor(shell.StatusAttention)))
			ui.Spacer()
			ui.PrimaryButton("去配置").OnClick(openSettings)
		})
		ui.Text(cfg.Reason).Style(shellBodyText)
		ui.Text(researchConfigSummary(cfg)).Style(shellMutedText)
	})
}

// researchStartCard is the room the page keeps when no result is open. It
// says what a research run is — sourcing and compiling rules, not a backtest —
// and points at the one way to start one, in the page header. The history on
// the left only reads.
func researchStartCard() {
	ui.Column().Style(style.Of(shellCardStyle, style.Gap(12))).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Text("开始研究").Style(shellSectionTitle)
			ui.Spacer()
			ui.Text("点右上角「新建研究」发起").Style(shellMutedText)
		})
		ui.Text("研究不是回测：AI 先检索并抓取真实来源，把入场、出场、仓位规则变成带引用的声明；核验冲突后编译成可执行的方法变体，最后排队等待真实数据验证。").Style(shellBodyText)
		ui.Text("来源不足时明确返回「证据不足」，不会编造阈值、收益或回测结果。").Style(shellMutedText)
		ui.Text("一次研究依次经过").Style(researchFormLabel)
		researchStepChips(-1)
	})
}

// researchRunCard is the running task: the steps of the run, where it is,
// how long it has been going, and the way to stop it.
func researchRunCard(stage func() string, note func() string, elapsed func() int64, cancel func()) {
	ui.Column().Style(style.Of(shellCardStyle, style.Gap(12))).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text("研究进行中").Style(shellSectionTitle)
			ui.Spacer()
			ui.Text(func() string { return "已用时 " + formatResearchElapsed(elapsed()) }).Style(shellMutedText)
			ui.Button("取消研究").OnClick(cancel)
		})
		ui.Text(func() string { return "阶段：" + stage() }).Style(style.Of(shellBodyText, style.FontWeight(style.Bold), style.TextColor(shell.Primary)))
		// The steps follow the run: the chip of the stage the run is
		// at is the one that is marked.
		ui.DynamicOn(func() string { return stage() }, func(string) {
			researchStepChips(researchStageIndex(stage()))
		})
		ui.Text(note).Style(shellMutedText)
		ui.Text("运行期间不能重复提交；研究需要联网抓取来源，超时上限见上方配置。").Style(shellMutedText)
	})
}

// researchErrorCard is a failed run: what went wrong in words a reader can
// act on, the raw reason, and the ways forward.
func researchErrorCard(err func() string, retry func(), edit func(), useURL func()) {
	title, hint := researchErrorHint(err())
	ui.Column().Style(style.Of(shellCardStyle, style.Gap(10))).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Text(title).Style(style.Of(shellSectionTitle, style.TextColor(shell.StatusBlocked)))
		})
		ui.Text(hint).Style(shellBodyText)
		ui.Text(func() string { return err() }).Style(style.Of(style.FontSize(shell.FontMuted), style.TextColor(shell.TextMuted)))
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.PrimaryButton("重试").OnClick(retry)
			ui.Button("换个输入").OnClick(edit)
			ui.Button("用资料链接").OnClick(useURL)
		})
	})
}

// researchErrorHint turns a failure into a sentence and a next step.
func researchErrorHint(raw string) (string, string) {
	switch {
	case strings.Contains(raw, "没有 JSON") || strings.Contains(raw, "no JSON object") || strings.Contains(raw, "JSON"):
		return "模型没有返回可用的结果",
			"回答里没有能解析的 JSON。可以重试一次，或在「高级设置」里换一个模型。"
	case strings.Contains(raw, "全部抓取失败"):
		return "没有取到任何来源",
			"候选页面都抓不下来。点「用资料链接」直接给一个能打开的页面，这条路最稳；也可以用「自定义描述」写下规则再让 AI 去找来源。"
	case strings.Contains(raw, "超时") || strings.Contains(raw, "deadline"):
		return "研究超时",
			"抓取和生成超过了时间上限。可以重试，或把验证范围缩小到一只股票。"
	case strings.Contains(raw, "内核"):
		return "研究服务没有就绪",
			"内核已关闭或未初始化。联网后重启桌面端再试。"
	case strings.Contains(raw, "证据不足"):
		return "来源不足",
			"这次研究没有找到足够可追溯的规则。可以换一个更具体的名称或页面再试。"
	default:
		return "研究失败",
			"这次运行没有产出结果。可以重试，或改用「资料链接」直接给一个可访问的页面。"
	}
}

// researchStepChips draws the steps of a run. The current step is the one
// the run is at; the steps before it are behind.
func researchStepChips(current int) {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
		for i, label := range researchStageOrder {
			state := "todo"
			switch {
			case current < 0:
				state = "todo"
			case i < current:
				state = "done"
			case i == current:
				state = "active"
			}
			fill, text := researchStepColors(state)
			ui.Row().Style(style.Of(
				style.Gap(6),
				style.Align(style.Center),
				style.Padding(6, 10),
				style.Radius(shell.Radius8),
				style.Background(fill),
			)).Children(func() {
				ui.Text(fmt.Sprintf("%d", i+1)).Style(style.Of(style.FontSize(shell.FontMuted), style.TextColor(text)))
				ui.Text(label).Style(style.Of(style.FontSize(shell.FontBody), style.TextColor(text)))
			})
		}
	})
}

// researchStepColors gives a step its fill and its text colour.
func researchStepColors(state string) (style.Color, style.Color) {
	switch state {
	case "active":
		return shell.Primary, style.Hex("#0b1220")
	case "done":
		return style.Hex("#14532d"), style.Hex("#bbf7d0")
	default:
		return shell.Surface, shell.TextMuted
	}
}

// researchStageIndex is where the run is in the list of steps.
func researchStageIndex(stage string) int {
	for i, label := range researchStageOrder {
		if label == stage {
			return i
		}
	}
	return -1
}

// researchForm is the state the new-research dialog edits. Keeping it in
// one value lets the dialog be built apart from the page that starts the run.
type researchForm struct {
	kind      *ui.Signal[int]
	value     *ui.Signal[string]
	stockCode *ui.Signal[string]
	model     *ui.Signal[string]
	advanced  *ui.Signal[bool]
	err       *ui.Signal[string]
}

// researchFormDialog is the form a run starts from. Labels are visible text:
// Element.Label only names a control for assistive technology and tests, so a
// form that uses it alone shows a row of unlabelled boxes to the reader.
func researchFormDialog(open *ui.Signal[bool], cfg ResearchConfig, running *ui.Signal[bool], form researchForm, start func()) {
	formDialog(open, "新建研究",
		"AI 会实际检索并抓取来源；找不到可靠规则时明确返回「证据不足」，不会补造阈值或收益。",
		720,
		func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
				ui.Text("1 · 研究什么").Style(researchFormLabel)
				ui.Text("选择输入方式，再写下方法名称、资料链接或你自己的描述。").Style(shellMutedText)
				ui.Segmented(form.kind, researchKindLabels...).FillEqually().Label("研究类型")

				ui.Text("研究输入（必填）").Style(researchFormLabel)
				ui.TextArea(form.value).
					Placeholder(func() string { return researchKindPlaceholder(form.kind.Get()) }).
					Lines(3, 6).Label("研究输入")
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true))).Children(func() {
					ui.Button("填入示例").OnClick(func() { form.value.Set(researchKindExample(form.kind.Peek())) })
					ui.Text(func() string { return researchKindHint(form.kind.Get()) }).Style(shellMutedText)
				})

				ui.Text("2 · 验证范围（可选）").Style(researchFormLabel)
				ui.Text("填股票代码：只为这只股票排队验证；留空：在全市场验证。").Style(shellMutedText)
				ui.TextInput(form.stockCode).Placeholder("例如 600519").Label("股票代码")

				collapsibleCard("高级设置", "默认使用系统配置中的模型；一般不需要改。", form.advanced, func() {
					ui.Text("模型覆盖（本轮有效）").Style(researchFormLabel)
					ui.TextInput(form.model).Placeholder("例如 deepseek-chat").Label("模型覆盖")
				})

				ui.Text("开始研究后会做什么").Style(researchFormLabel)
				ui.Text("检索来源 → 抓取正文 → 编写声明 → 核验引用 → 拆分冲突 → 编译变体 → 入队验证").Style(shellMutedText)

				ui.Show(func() bool { return !cfg.Available }, func() {
					ui.Text("需要先配置模型后才能发起研究。").Style(shellMutedText)
				})
				ui.Show(func() bool { return form.err.Get() != "" }, func() {
					ui.Text(func() string { return form.err.Get() }).Style(shellErrorText)
				})
			})
		},
		func() {
			FormDialogFoot(func() {
				ui.Button("取消").OnClick(func() {
					form.err.Set("")
					open.Set(false)
				})
				ui.PrimaryButton("开始研究").
					Disabled(func() bool { return running.Get() || !cfg.Available }).
					OnClick(start)
			})
		},
	)
}

// The steps a run reports, in the order the run walks them. The page and the
// form say the same words so the progress a reader watches is familiar.
var researchStageOrder = []string{
	ResearchStagePrepare,
	ResearchStageRetrieve,
	ResearchStageFetch,
	ResearchStageCompose,
	ResearchStageVerify,
	ResearchStageConflicts,
	ResearchStageCompile,
	ResearchStageEnqueue,
}

// researchSteps is the list of steps the start card shows.
var researchSteps = researchStageOrder

var researchFormLabel = style.Of(shellBodyText, style.FontWeight(style.Bold))

const (
	researchKindNameIndex = iota
	researchKindURLIndex
	researchKindTextIndex
)

var researchKindLabels = []string{"方法名称", "资料链接", "自定义描述"}

func researchKindOf(index int) methodresearch.InputKind {
	switch index {
	case researchKindURLIndex:
		return methodresearch.InputURL
	case researchKindTextIndex:
		return methodresearch.InputText
	default:
		return methodresearch.InputName
	}
}

func researchKindPlaceholder(index int) string {
	switch index {
	case researchKindURLIndex:
		return "粘贴方法资料的公开 URL，例如 https://www.turtletrader.com/rules/"
	case researchKindTextIndex:
		return "用一段话描述方法的入场、出场和仓位规则，AI 会去找来源核实"
	default:
		return "输入方法名称，例如 海龟交易法"
	}
}

func researchKindHint(index int) string {
	switch index {
	case researchKindURLIndex:
		return "AI 会抓取正文并校验内容哈希，内网地址会被拒绝。"
	case researchKindTextIndex:
		return "描述里没有来源的规则不会被当作事实。"
	default:
		return "AI 会先搜真实来源，再交叉核验。"
	}
}

func researchKindExample(index int) string {
	switch index {
	case researchKindURLIndex:
		return "https://www.turtletrader.com/rules/"
	case researchKindTextIndex:
		return "价格突破过去 20 日最高价时买入，跌破过去 10 日最低价时卖出；每次投入资金的 10%。"
	default:
		return "海龟交易法"
	}
}

// researchResultCard draws one verified result: what it says, what it stands
// on, and what it is waiting for. Every cell is a field of the result.
func researchResultCard(
	r *methodresearch.ResearchResult,
	tab *ui.Signal[int],
	opener ResearchOpener,
	statusBadge func(string),
	copyJSON func(*methodresearch.ResearchResult),
	notice *ui.Signal[string],
) {
	if r == nil {
		return
	}
	openURL := func(rawURL string) {
		if opener == nil {
			notice.Set("当前环境不能打开外部链接")
			return
		}
		if err := opener.OpenResearchSource(rawURL); err != nil {
			notice.Set("打开来源失败：" + err.Error())
		}
	}

	executable := 0
	for _, report := range r.Compilations {
		if report.Executable {
			executable++
		}
	}

	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Text(researchResultTitle(r)).Style(style.Of(
				style.FontSize(shell.FontSizeDisplay),
				style.FontWeight(style.Bold),
				style.TextColor(shell.Text),
			))
			statusBadge(ResearchStatusLabel(r.Status))
			ui.Spacer()
			ui.Button("复制 JSON").OnClick(func() { copyJSON(r) })
		})
		if r.Summary != "" {
			ui.Text(r.Summary).Style(shellBodyText)
		}

		researchFacts(
			"来源", fmt.Sprintf("%d", len(r.Sources)),
			"规则声明", fmt.Sprintf("%d", len(r.Claims)),
			"冲突", fmt.Sprintf("%d", len(r.Conflicts)),
			"变体", fmt.Sprintf("%d（可执行 %d）", len(r.Compilations), executable),
			"验证任务", fmt.Sprintf("%d", len(r.ValidationJobs)),
		)

		researchMetaRow("研究 ID", r.ResearchID)
		researchMetaRow("方法家族", r.FamilyID)
		researchMetaRow("输入", researchInputLabel(r.Input))
		if r.Input.StockCode != "" {
			researchMetaRow("验证股票", r.Input.StockCode)
		}
		researchMetaRow("创建时间", r.CreatedAt.Local().Format("2006-01-02 15:04:05"))
		researchMetaRow("结果哈希", r.ResultHash)

		if len(r.RejectionReasons) > 0 {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(4), style.Padding(10, 12), style.Radius(shell.Radius8), style.Background(shell.Surface))).Children(func() {
				ui.Text("未采用的证据（不参与结论）").Style(style.Of(shellBodyText, style.FontWeight(style.Bold)))
				for _, reason := range r.RejectionReasons {
					ui.Text("· " + reason).Style(shellMutedText)
				}
			})
		}

		ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Tabs(tab, "来源", "声明", "冲突", "变体", "验证任务")
		})
		ui.TabPanels(tab,
			func() { researchSourcePanel(r, openURL) },
			func() { researchClaimPanel(r) },
			func() { researchConflictPanel(r) },
			func() { researchVariantPanel(r) },
			func() { researchJobPanel(r) },
		)
	})
}

// researchFacts is the one line of counts a reader looks at first.
func researchFacts(pairs ...string) {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
		for i := 0; i+1 < len(pairs); i += 2 {
			label := pairs[i]
			value := pairs[i+1]
			ui.Row().Style(style.Of(
				style.Gap(6),
				style.Align(style.Center),
				style.Padding(4, 10),
				style.Radius(shell.Radius8),
				style.Background(shell.Surface),
			)).Children(func() {
				ui.Text(label).Style(shellMutedText)
				ui.Text(value).Style(style.Of(style.FontSize(shell.FontBody), style.FontWeight(style.Bold), style.TextColor(shell.Text)))
			})
		}
	})
}

// researchSourcePanel is the 来源 tab: what was really fetched.
func researchSourcePanel(r *methodresearch.ResearchResult, openURL func(string)) {
	rows := make([]PageRow, 0, len(r.Sources))
	for _, s := range r.Sources {
		rows = append(rows, pageRow(map[string]string{
			"title":     s.Title,
			"publisher": s.Publisher,
			"tier":      string(s.Tier),
			"time":      s.RetrievedAt.Local().Format("2006-01-02 15:04"),
			"url":       s.URL,
		}))
	}
	researchTableBody("primary 为一手来源（作者或官方发布），secondary 为二手转述；点击 URL 在系统浏览器打开。",
		[]PageColumn{{"title", "标题"}, {"publisher", "发布方"}, {"tier", "层级"}, {"time", "抓取时间"}, {"url", "URL"}},
		rows, openURL)
}

// researchClaimPanel is the 声明 tab: the rules the run wrote down and the
// excerpts they rest on.
func researchClaimPanel(r *methodresearch.ResearchResult) {
	citations := map[string]methodresearch.Citation{}
	for _, c := range r.Citations {
		citations[c.ID] = c
	}
	rows := make([]PageRow, 0, len(r.Claims))
	for _, c := range r.Claims {
		excerpt := ""
		for _, id := range c.CitationIDs {
			if cite, ok := citations[id]; ok {
				excerpt = cite.Excerpt
				break
			}
		}
		rows = append(rows, pageRow(map[string]string{
			"field":      c.Field,
			"key":        c.Key,
			"value":      c.Value,
			"provenance": researchProvenanceLabel(c.Provenance),
			"excerpt":    excerpt,
		}))
	}
	researchTableBody("每条声明都挂着来源里的原句；依据为 ai_inference 的声明是 AI 的推断，不是来源的事实。",
		[]PageColumn{{"field", "字段"}, {"key", "键"}, {"value", "取值"}, {"provenance", "依据"}, {"excerpt", "引用摘录"}},
		rows, nil)
}

// researchConflictPanel is the 冲突 tab: the same key with different values.
func researchConflictPanel(r *methodresearch.ResearchResult) {
	rows := make([]PageRow, 0, len(r.Conflicts))
	for _, c := range r.Conflicts {
		rows = append(rows, pageRow(map[string]string{
			"key":    c.Key,
			"values": strings.Join(c.Values, " / "),
			"claims": strings.Join(c.ClaimIDs, ", "),
		}))
	}
	researchTableBody("同一语义键下来源取值不一致：保留为独立声明，由变体显式选择，不合并。",
		[]PageColumn{{"key", "键"}, {"values", "取值"}, {"claims", "涉及声明"}},
		rows, nil)
}

// researchVariantPanel is the 变体 tab: what was compiled and why it did not
// compile when it did not.
func researchVariantPanel(r *methodresearch.ResearchResult) {
	rows := make([]PageRow, 0, len(r.Compilations))
	for _, c := range r.Compilations {
		executable := "不可执行"
		if c.Executable {
			executable = "可执行"
		}
		blocker := strings.Join(c.Blockers, "；")
		if blocker == "" {
			blocker = "—"
		}
		rows = append(rows, pageRow(map[string]string{
			"variant":    c.VariantID,
			"executable": executable,
			"blockers":   blocker,
		}))
	}
	researchTableBody("可执行表示编译器接受且规则 DSL 完整；拒绝原因逐条保留。",
		[]PageColumn{{"variant", "变体"}, {"executable", "是否可执行"}, {"blockers", "拒绝原因"}},
		rows, nil)
}

// researchJobPanel is the 验证任务 tab: what is waiting for real data.
func researchJobPanel(r *methodresearch.ResearchResult) {
	rows := make([]PageRow, 0, len(r.ValidationJobs))
	for _, job := range r.ValidationJobs {
		rows = append(rows, pageRow(map[string]string{
			"job":       job.JobID,
			"variant":   job.VariantID,
			"scope":     job.Scope,
			"stock":     job.StockCode,
			"jobstatus": deskJobStatusLabel(job.Status),
		}))
	}
	researchTableBody("只把可执行变体入队；scope 为 single_stock 或 universe_all。",
		[]PageColumn{{"job", "任务"}, {"variant", "变体"}, {"scope", "范围"}, {"stock", "股票"}, {"jobstatus", "状态"}},
		rows, nil)
}

// researchProvenanceLabel is the word a reader understands for where a claim
// comes from.
func researchProvenanceLabel(p methodresearch.Provenance) string {
	switch p {
	case methodresearch.ProvenancePrimary:
		return "一手来源"
	case methodresearch.ProvenanceSecondary:
		return "二手来源"
	case methodresearch.ProvenanceInference:
		return "AI 推断"
	case methodresearch.ProvenanceUser:
		return "用户描述"
	default:
		return string(p)
	}
}

// researchTableBody is one section of a result: a header row and its rows.
// Keys are the row index, so equal cell values stay distinct.
func researchTableBody(hint string, columns []PageColumn, rows []PageRow, openURL func(string)) {
	ui.Text(hint).Style(shellMutedText)
	ui.Show(func() bool { return len(rows) == 0 }, func() {
		ui.Text("（无）").Style(shellMutedText)
	})
	ui.Show(func() bool { return len(rows) > 0 }, func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(0, 8))).Children(func() {
			ui.For(func() []PageColumn { return columns },
				func(c PageColumn) string { return c.Key },
				func(c PageColumn) {
					ui.Text(c.Label).Style(style.Of(
						style.Width(researchColumnWidth(c.Key)),
						style.SingleLine(true),
						style.FontSize(shell.FontLabel),
						style.FontWeight(style.Bold),
						style.TextColor(shell.TextMuted),
					))
				})
		})
		ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.MaxHeight(420), style.Gap(4))).Children(func() {
			type keyedRow struct {
				Index int
				Row   PageRow
			}
			ui.For(func() []keyedRow {
				out := make([]keyedRow, len(rows))
				for i, row := range rows {
					out[i] = keyedRow{Index: i, Row: row}
				}
				return out
			}, func(k keyedRow) string { return fmt.Sprintf("%d", k.Index) }, func(k keyedRow) {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(4, 8))).Children(func() {
					ui.For(func() []PageColumn { return columns },
						func(c PageColumn) string { return c.Key },
						func(c PageColumn) {
							researchCell(k.Row, c, openURL)
						})
				})
			})
		})
	})
}

// researchCell draws one cell. A source URL cell opens in the system browser
// when clicked; every cell shows its whole value in a tooltip once truncated.
func researchCell(row PageRow, column PageColumn, openURL func(string)) {
	value := row.Cells[column.Key]
	width := researchColumnWidth(column.Key)
	if value == "" {
		ui.Text("—").Style(style.Of(style.Width(width), style.SingleLine(true), style.TextColor(shell.TextMuted)))
		return
	}
	cell := ui.Text(value).Style(style.Of(
		style.Width(width),
		style.SingleLine(true),
		style.FontSize(shell.FontBody),
		style.TextColor(shell.Text),
	)).Tooltip(value)
	if column.Key == "url" && openURL != nil {
		cell = cell.Style(style.Of(
			style.Width(width),
			style.SingleLine(true),
			style.FontSize(shell.FontBody),
			style.TextColor(shell.Primary),
		)).OnClick(func() { openURL(value) })
	}
}

// researchColumnWidths are the fixed widths of a result table's columns.
var researchColumnWidths = map[string]int{
	"title": 220, "publisher": 140, "tier": 88, "time": 120, "url": 260,
	"field": 76, "key": 150, "value": 200, "provenance": 96, "excerpt": 260,
	"values": 220, "claims": 180,
	"variant": 180, "executable": 96, "blockers": 320,
	"job": 220, "scope": 110, "stock": 96, "jobstatus": 96,
}

func researchColumnWidth(key string) int {
	if width, ok := researchColumnWidths[key]; ok {
		return width
	}
	return 120
}

// researchMetaRow is one label / value line of the result header.
func researchMetaRow(label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
		ui.Text(label).Style(style.Of(style.Width(84), style.FontSize(shell.FontMuted), style.TextColor(shell.TextMuted)))
		ui.Text(value).Style(style.Of(style.FontSize(shell.FontBody), style.TextColor(shell.Text), style.MinWidth(0), style.SingleLine(true))).Tooltip(value)
	})
}

// researchStatusColors gives a status badge its fill and its text colour.
func researchStatusColors(label string) (style.Color, style.Color) {
	switch label {
	case ResearchStatusComplete:
		return shell.StatusOK, style.Hex("#0b1220")
	case ResearchStatusConflict:
		return shell.StatusAttention, style.Hex("#0b1220")
	case ResearchStatusFailed:
		return shell.StatusBlocked, style.Hex("#ffffff")
	default:
		return style.Hex("#334155"), style.Hex("#e2e8f0")
	}
}

func researchConfigSummary(cfg ResearchConfig) string {
	parts := make([]string, 0, 4)
	if cfg.Provider != "" {
		parts = append(parts, "provider "+cfg.Provider)
	}
	if cfg.Model != "" {
		parts = append(parts, "model "+cfg.Model)
	}
	if cfg.Timeout != "" {
		parts = append(parts, "超时 "+cfg.Timeout)
	}
	if cfg.APIKeyEnv != "" {
		state := "未设置"
		if cfg.KeyPresent {
			state = "已设置"
		}
		parts = append(parts, cfg.APIKeyEnv+" "+state)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " · ") + "（只显示环境变量名，不显示密钥值）"
}

func researchRowTitle(s ResearchSummary) string {
	if strings.TrimSpace(s.MethodName) != "" {
		return s.MethodName
	}
	return s.ID
}

func researchRowMeta(s ResearchSummary) string {
	when := s.CreatedAt.Local().Format("2006-01-02 15:04")
	if s.FamilyID == "" {
		return when
	}
	return when + " · " + s.FamilyID
}

func researchResultTitle(r *methodresearch.ResearchResult) string {
	if r == nil {
		return "研究结果"
	}
	if strings.TrimSpace(r.MethodName) != "" {
		return r.MethodName
	}
	if strings.TrimSpace(r.Input.Value) != "" {
		return r.Input.Value
	}
	return r.ResearchID
}

func researchInputLabel(in methodresearch.ResearchInput) string {
	kind := "名称"
	switch in.Kind {
	case methodresearch.InputURL:
		kind = "URL"
	case methodresearch.InputText:
		kind = "文本"
	}
	return kind + "：" + in.Value
}

func formatResearchElapsed(seconds int64) string {
	if seconds < 0 {
		seconds = 0
	}
	if seconds < 60 {
		return fmt.Sprintf("%d 秒", seconds)
	}
	return fmt.Sprintf("%d 分 %02d 秒", seconds/60, seconds%60)
}

// researchEndedText says why a run stopped when its progress channel closed
// without a Done event: the task was dropped — the kernel's runner had been
// shut down — or it stopped before it could report. The page says so instead
// of staying in the running state forever.
func researchEndedText(lastStage string) string {
	if lastStage = strings.TrimSpace(lastStage); lastStage != "" {
		return "研究已结束（最后阶段：" + lastStage + "），但没有收到完成事件：请重试或刷新研究历史。"
	}
	return "研究已结束，但没有收到完成事件：请重试或刷新研究历史。"
}
