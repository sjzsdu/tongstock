package desktop

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
)

// PoolFormService is what the writable stock pool page calls.
type PoolFormService interface {
	ListPageService
	PoolDetail(id string) (PoolDetail, error)
	SavePool(in PoolInput) (stockpool.StockPool, error)
	DeletePool(id string) error
	SearchBlocks(query string) ([]BlockChoice, error)
}

// poolFormHint is what the pool dialog says its fields take.
const poolFormHint = "填写名称与筛选条件；点「添加条件」逐条配置，保存后立即生效。"

// The pool page has two views: the list of pools, and the detail of one
// pool with the stocks its conditions match right now.
const (
	poolViewList = iota
	poolViewDetail
)

// poolMemberColumns are the columns of the 成分股 table in the detail view.
var poolMemberColumns = []PageColumn{
	{"code", "代码"}, {"name", "名称"}, {"exchange", "交易所"},
	{"price", "现价"}, {"change", "涨跌幅"}, {"cap", "流通市值（亿）"},
	{"turnover", "换手率"},
}

// PoolPage is 股票池 with its write paths, create, edit and delete, and a
// detail view of one pool. A click on a row opens the detail of that pool;
// the detail shows its conditions in Chinese and the stocks they match
// against the current securities master. 新建股票池 opens an empty form,
// and both writes take their input on the window thread and write in the
// background, so the window never waits on the write lock; delete asks
// first.
func PoolPage(svc PoolFormService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageBlocks)
		})
		detailID := ui.NewSignal("")
		detail := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s", revision.Get(), detailID.Get())
		}, func(ctx context.Context, key string) (PoolDetail, error) {
			id := key[strings.Index(key, "|")+1:]
			if id == "" {
				return PoolDetail{}, nil
			}
			return svc.PoolDetail(id)
		})
		view := ui.NewSignal(poolViewList)
		meta := ui.NewSignal("")
		id := ui.NewSignal("")
		name := ui.NewSignal("")
		desc := ui.NewSignal("")
		blockFile := ui.NewSignal("")
		blockName := ui.NewSignal("")
		blockQuery := ui.NewSignal("")
		blockResults := ui.NewSignalFunc([]BlockChoice(nil), func(a, b []BlockChoice) bool {
			return len(a) == len(b)
		})
		blockErr := ui.NewSignal("")
		// rows are the conditions of the form: a slice, so no plain signal
		// compares it.
		rows := ui.NewSignalFunc([]*poolFilterRow(nil), func(a, b []*poolFilterRow) bool {
			return slices.Equal(a, b)
		})
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		progress := ui.NewSignal("")
		busy := ui.NewSignal(false)
		formOpen := ui.NewSignal(false)
		confirmDelete := ui.NewSignal(false)
		// pendingDelete is the ID the open confirmation names, taken on the
		// window thread when the user asks to delete.
		pendingDelete := ui.NewSignal("")
		// seq numbers the condition rows, so a row keeps its key and its
		// labels while its neighbours come and go.
		seq := 0
		nextSeq := func() int {
			seq++
			return seq
		}
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// Block search: typing filters blocks across every block file.
		searchBlocks := func(value string) {
			value = strings.TrimSpace(value)
			if value == "" {
				blockResults.Set(nil)
				blockErr.Set("")
				return
			}
			c := ui.Current()
			go func() {
				res, err := svc.SearchBlocks(value)
				c.Post(func() {
					if err != nil {
						blockErr.Set(err.Error())
						blockResults.Set(nil)
						return
					}
					blockErr.Set("")
					blockResults.Set(res)
				})
			}()
		}

		// openNew opens the dialog for a new pool: empty fields and no
		// conditions.
		openNew := func() {
			id.Set("")
			name.Set("")
			desc.Set("")
			blockFile.Set("")
			blockName.Set("")
			blockQuery.Set("")
			blockResults.Set(nil)
			blockErr.Set("")
			rows.Set(nil)
			errText.Set("")
			message.Set("")
			formOpen.Set(true)
		}
		// openEditPool opens the dialog with the pool already in it: the
		// user changes what they want and saves.
		openEditPool := func(pid, pname, pdesc, pBlockFile, pBlockName, filtersJSON string) {
			id.Set(pid)
			name.Set(pname)
			desc.Set(pdesc)
			blockFile.Set(pBlockFile)
			blockName.Set(pBlockName)
			blockQuery.Set("")
			blockResults.Set(nil)
			blockErr.Set("")
			rows.Set(poolFilterRowsFromJSON(filtersJSON, nextSeq))
			errText.Set("")
			message.Set("")
			formOpen.Set(true)
		}
		// openDetail shows the detail view of the pool whose ID it is.
		openDetail := func(row PageRow) {
			detailID.Set(row.Cells["id"])
			meta.Set("")
			view.Set(poolViewDetail)
			refresh()
		}
		// backToList returns to the pool list.
		backToList := func() {
			detailID.Set("")
			meta.Set("")
			view.Set(poolViewList)
			refresh()
		}
		addRow := func() {
			row := newPoolFilterRow(nextSeq())
			rows.Update(func(list []*poolFilterRow) []*poolFilterRow {
				out := make([]*poolFilterRow, 0, len(list)+1)
				out = append(out, list...)
				return append(out, row)
			})
		}
		removeRow := func(target int) {
			rows.Update(func(list []*poolFilterRow) []*poolFilterRow {
				out := make([]*poolFilterRow, 0, len(list))
				for _, r := range list {
					if r.seq != target {
						out = append(out, r)
					}
				}
				return out
			})
		}

		save := func() {
			// Snapshot the form before leaving the window thread.
			in := PoolInput{
				ID:          strings.TrimSpace(id.Peek()),
				Name:        strings.TrimSpace(name.Peek()),
				Description: strings.TrimSpace(desc.Peek()),
				BlockFile:   strings.TrimSpace(blockFile.Peek()),
				BlockName:   strings.TrimSpace(blockName.Peek()),
			}
			if in.Name == "" {
				errText.Set("请填写股票池名称")
				return
			}
			filtersRaw, err := poolFiltersFromRows(rows.Peek())
			if err != nil {
				errText.Set(err.Error())
				return
			}
			in.Filters = filtersRaw
			busy.Set(true)
			progress.Set("正在保存股票池…")
			errText.Set("")
			message.Set("")
			c := ui.Current()
			go func() {
				pool, err := svc.SavePool(in)
				c.Post(func() {
					busy.Set(false)
					progress.Set("")
					if err != nil {
						errText.Set("保存失败：" + err.Error())
						return
					}
					errText.Set("")
					message.Set(fmt.Sprintf("已保存股票池 %s（%s）", pool.ID, pool.Name))
					formOpen.Set(false)
					refresh()
				})
			}()
		}
		remove := func(target string) {
			busy.Set(true)
			progress.Set("正在删除股票池…")
			errText.Set("")
			message.Set("")
			c := ui.Current()
			go func() {
				err := svc.DeletePool(target)
				c.Post(func() {
					busy.Set(false)
					progress.Set("")
					if err != nil {
						errText.Set("删除失败：" + err.Error())
						return
					}
					errText.Set("")
					message.Set("已删除股票池 " + target)
					if id.Peek() == target {
						id.Set("")
						formOpen.Set(false)
					}
					if view.Peek() == poolViewDetail && detailID.Peek() == target {
						detailID.Set("")
						meta.Set("")
						view.Set(poolViewList)
					}
					refresh()
				})
			}()
		}
		// askDelete opens the confirmation for the pool the detail shows.
		askDelete := func(target string) {
			target = strings.TrimSpace(target)
			if target == "" {
				errText.Set("请先选择要删除的股票池")
				return
			}
			pendingDelete.Set(target)
			confirmDelete.Set(true)
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			ui.Watch(func() string { return blockQuery.Get() }, func(v, _ string) { searchBlocks(v) })
			PageHeader("股票池", func() string { return meta.Get() }, func() {
				ui.Show(func() bool { return view.Get() == poolViewList }, func() {
					ui.Button("刷新").Disabled(func() bool { return busy.Get() }).OnClick(refresh)
					ui.PrimaryButton("新建股票池").
						Disabled(func() bool { return busy.Get() }).
						OnClick(openNew)
				})
				ui.Show(func() bool { return view.Get() == poolViewDetail }, func() {
					ui.Button("返回股票池").OnClick(backToList)
					ui.Button("编辑股票池").Disabled(func() bool { return busy.Get() }).OnClick(func() {
						d := detail.Get()
						if d.ID == "" {
							return
						}
						openEditPool(d.ID, d.Name, d.Description, d.BlockFile, d.BlockName, d.FiltersJSON)
					})
					ui.Button("删除股票池").
						Disabled(func() bool { return busy.Get() }).
						OnClick(func() { askDelete(detail.Get().ID) })
				})
			})
			OfflineBanner(svc)
			ui.Show(func() bool { return message.Get() != "" }, func() {
				ui.Text(func() string { return message.Get() }).Style(shellMutedText)
			})
			ui.Show(func() bool { return errText.Get() != "" && !formOpen.Get() }, func() {
				ui.Text(func() string { return errText.Get() }).Style(shellErrorText)
			})

			// ---- list view -------------------------------------------------
			ui.Show(func() bool { return view.Get() == poolViewList }, func() {
				ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
					ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(16))).Children(func() {
						ui.Errored(func(err error, reset func()) {
							ErrorState(err, reset)
						}, func() {
							ui.Loading(func() {
								LoadingRows(3)
							}, func() {
								listEmptyNote(data)
								ui.Show(func() bool { return len(data.Get().Rows) > 0 }, func() {
									ui.Text("点击某一行查看股票池详情。").Style(shellMutedText)
								})
								ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(320))).Children(func() {
									deskTableOf(data, DeskTableOptions{
										PageID: PageBlocks,
										// A row opens the detail of its
										// pool: the ID column is the key
										// the row carries.
										DrillKey:   "id",
										Rows:       func() []PageRow { return data.Get().Rows },
										OnActivate: openDetail,
										EmptyTitle: "没有数据",
										EmptyHint:  func() string { return data.Get().Note },
									})
								})
							})
						})
					})
				})
			})

			// ---- detail view ----------------------------------------------
			ui.Show(func() bool { return view.Get() == poolViewDetail }, func() {
				ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
					ui.Watch(func() string {
						d := detail.Get()
						if d.ID == "" {
							return ""
						}
						parts := []string{d.Name}
						if strings.TrimSpace(d.Description) != "" {
							parts = append(parts, d.Description)
						}
						parts = append(parts, fmt.Sprintf("成分股 %d 只", d.Count))
						return strings.Join(parts, " · ")
					}, func(v, _ string) { meta.Set(v) })
					ui.Loading(func() { LoadingRows(3) }, func() {
						getDetail := detail.Get
						// The cards rebuild when the detail lands: their
						// figures are formatted once, so the reactive
						// boundary re-runs them on the async change.
						ui.Dynamic(func() {
							poolDetailCards(getDetail)
							poolDetailConditions(getDetail)
							poolDetailNote(getDetail)
						})
						ui.Column().Style(style.Of(
							style.Width(style.Fill),
							style.Grow(1),
							style.MinHeight(220),
						)).Children(func() {
							DeskTable(DeskTableOptions{
								PageID:  PagePoolMembers,
								Columns: poolMemberColumns,
								Rows:    func() []PageRow { return poolMemberRows(getDetail().Members) },
								OnActivate: func(row PageRow) {
									openStock(navigate, row.Cells["code"])
								},
								FillHeight: true,
								EmptyTitle: "没有符合条件的股票",
								EmptyHint: func() string {
									return "当前筛选条件下没有匹配的股票。若刚同步证券主数据，可返回列表后点刷新。"
								},
							})
						})
					})
				})
			})

			// Adding and editing a pool happen in a dialog over the list,
			// so the table keeps the room it has. The panel is wider than
			// a one-field form: a condition row carries several controls.
			formDialog(formOpen, "新建 / 编辑股票池", poolFormHint, 720, func() {
				ui.Show(func() bool { return id.Get() != "" }, func() {
					ui.Text(func() string { return "正在编辑股票池 " + id.Get() }).Style(shellMutedText)
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
					poolFormField("名称", "股票池名称", "核心持仓", name)
					poolFormField("描述", "股票池描述", "说明（可留空）", desc)
				})
				poolBlockSelector(blockFile, blockName, blockQuery, blockResults, blockErr)
				poolConditionEditor(rows, addRow, removeRow)
				ui.Show(func() bool { return progress.Get() != "" }, func() {
					ui.Text(func() string { return progress.Get() }).Style(shellMutedText)
				})
				ui.Show(func() bool { return errText.Get() != "" }, func() {
					ui.Text(func() string { return errText.Get() }).Style(shellErrorText)
				})
			}, func() {
				FormDialogFoot(func() {
					ui.Show(func() bool { return id.Get() != "" }, func() {
						ui.Button("删除股票池").Disabled(func() bool { return busy.Get() }).OnClick(func() {
							target := strings.TrimSpace(id.Peek())
							if target == "" {
								errText.Set("请先选择要删除的股票池")
								return
							}
							askDelete(target)
						})
					})
					ui.Button("取消").Disabled(func() bool { return busy.Get() }).OnClick(func() {
						errText.Set("")
						formOpen.Set(false)
					})
					ui.PrimaryButton("保存").Disabled(func() bool { return busy.Get() }).OnClick(save)
				})
			})
			confirmDialogOf(confirmDelete, "删除股票池", func() string {
				id := pendingDelete.Get()
				if id == "" {
					return "将删除该股票池，删除后不可恢复。"
				}
				return fmt.Sprintf("将删除股票池 %s，删除后不可恢复。", id)
			}, func() {
				remove(pendingDelete.Get())
			})
		})
	}
}

// ---- detail cards ----------------------------------------------------------

// poolDetailCards lays the overview tiles of the detail view out in a
// wrapping row: member count, market cap, average change, advance/decline
// and the time the pool was last saved.
func poolDetailCards(get func() PoolDetail) {
	d := get()
	updated := "—"
	if !d.UpdatedAt.IsZero() {
		updated = d.UpdatedAt.Format(dateLayout)
	}
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Wrap(true))).Children(func() {
		StatTile("成分股", fmt.Sprintf("%d 只", d.Count), nil)
		StatTile("流通市值合计（亿）", formatCap(d.LiuCap), nil)
		StatTile("平均涨跌", formatChange(d.AvgChange, d.Up+d.Down+d.Flat > 0), func() string { return changeTone(d.AvgChange) })
		StatTile("上涨 / 下跌", fmt.Sprintf("%d / %d", d.Up, d.Down), nil)
		StatTile("更新时间", updated, nil)
	})
}

// poolDetailConditions shows the stored conditions of the pool in Chinese.
func poolDetailConditions(get func() PoolDetail) {
	d := get()
	if d.ID == "" {
		return
	}
	SectionCard("筛选条件", "", func() {
		if strings.TrimSpace(d.BlockName) != "" {
			label := d.BlockName
			if strings.TrimSpace(d.BlockFile) != "" {
				label = fmt.Sprintf("%s（%s）", d.BlockName, blockFileName(d.BlockFile))
			}
			ui.Text("基础板块：" + label).Style(shellBodyText)
		}
		ui.Text(poolFilterSummaryFromJSON(d.FiltersJSON)).Style(shellBodyText)
	})
}

// poolDetailNote is the line under the conditions: where the members come
// from and what the missing figures mean.
func poolDetailNote(get func() PoolDetail) {
	d := get()
	if d.ID == "" {
		return
	}
	noteCard("成分股按当前筛选条件从本地证券主数据实时计算；证券主数据同步更新后，名单会随之变化。" +
		"行情、市值与换手率缺失时以「—」显示，不记为 0。默认按流通市值从高到低排列。")
}

// poolBlockSelector is the optional base block picker of the pool dialog:
// the user may leave it empty (whole market) or pick one block from the
// search results that span every block file.
func poolBlockSelector(blockFile, blockName, blockQuery *ui.Signal[string], blockResults *ui.Signal[[]BlockChoice], blockErr *ui.Signal[string]) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8))).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
			ui.Text("基础板块（可选）").Style(shellSectionTitle)
			ui.Spacer()
			ui.Show(func() bool { return blockName.Get() != "" }, func() {
				ui.Button("清除").OnClick(func() {
					blockFile.Set("")
					blockName.Set("")
				})
			})
		})
		ui.Text("不选则在全市场应用筛选条件；选了则只在该板块成分股中应用。").Style(shellMutedText)
		ui.Show(func() bool { return blockName.Get() != "" }, func() {
			name := blockName.Get()
			file := blockFile.Get()
			label := name
			if file != "" {
				label = fmt.Sprintf("%s · %s", blockFileName(file), name)
			}
			ui.Text("已选：" + label).Style(shellBodyText)
		})
		ui.SearchField(blockQuery).
			Placeholder("搜索板块名称，如 银行 / 半导体").
			Label("搜索板块").
			Style(style.Width(style.Fill))
		ui.Show(func() bool { return blockErr.Get() != "" }, func() {
			ui.Text(func() string { return blockErr.Get() }).Style(shellErrorText)
		})
		ui.Show(func() bool { return len(blockResults.Get()) > 0 }, func() {
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.MaxHeight(160))).Children(func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(4))).Children(func() {
					for _, choice := range blockResults.Get() {
						choice := choice
						ui.Button(fmt.Sprintf("%s · %s", choice.FileName, choice.Name)).
							OnClick(func() {
								blockFile.Set(choice.File)
								blockName.Set(choice.Name)
								blockQuery.Set("")
								blockResults.Set(nil)
							})
					}
				})
			})
		})
	})
}

// poolMemberRows are the rows of the member table in the detail view.
func poolMemberRows(members []PoolMember) []PageRow {
	out := make([]PageRow, 0, len(members))
	for _, m := range members {
		price, change, turnover := "—", "—", "—"
		hasQuote := m.Price > 0 || m.ChangePct != 0
		if m.Price > 0 {
			price = fmt.Sprintf("%.2f", m.Price)
		}
		if hasQuote {
			change = formatChange(m.ChangePct, true)
		}
		if m.TurnoverRate > 0 {
			turnover = fmt.Sprintf("%.2f%%", m.TurnoverRate)
		}
		name := m.Name
		if strings.TrimSpace(name) == "" {
			name = m.Code
		}
		if m.ST {
			name += "（ST）"
		}
		out = append(out, pageRow(map[string]string{
			"code":     m.Code,
			"name":     name,
			"exchange": universeExchangeName(m.Exchange),
			"price":    price,
			"change":   change,
			"cap":      formatCap(m.MarketCap),
			"turnover": turnover,
		}))
	}
	return out
}
