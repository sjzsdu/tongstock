package desktop

import (
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The sizes of the F10 panel.
const (
	// companyLabelWidth is the width of the column of labels of a
	// listing. The values of a listing run long — a business scope, a
	// company profile — so they get the room that is left.
	companyLabelWidth = 180
)

// companyScrollStates keeps where every F10 column was left, so that the
// columns scroll on their own: one column does not move the other, and a
// column keeps the place it was left in.
type companyScrollStates struct {
	mu     sync.Mutex
	states map[string]*ui.ScrollState
}

// of is the scroll state of a column: the same one every time, so that the
// column comes back to the place it was left in.
func (c *companyScrollStates) of(block string) *ui.ScrollState {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.states == nil {
		c.states = map[string]*ui.ScrollState{}
	}
	state, ok := c.states[block]
	if !ok {
		state = ui.NewScrollState()
		c.states[block] = state
	}
	return state
}

// CompanyView keeps the catalogue and the chosen body in one read model so
// that a failed directory read does not hide a body that is already loaded,
// and vice versa.
type CompanyView struct {
	Block        string
	Categories   []CompanyCategory
	Content      CompanyContentView
	CatalogError string
	ContentError string
	// Saved is the beautification which was kept for this column: the
	// reader finds it again after the app is closed, and the page can tell
	// whether it still matches the column.
	Saved F10BeautifySaved
	// SavedError says why the kept beautification could not be read.
	SavedError string
}

// companyCatalogCache keeps the directory stable while the reader moves
// between blocks: choosing a column must not ask the service for the list
// again.
type companyCatalogCache struct {
	mu   sync.Mutex
	key  string
	cats []CompanyCategory
}

func (c *companyCatalogCache) get(key string, load func() ([]CompanyCategory, error)) ([]CompanyCategory, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key == key && c.cats != nil {
		return c.cats, nil
	}
	cats, err := load()
	if err != nil {
		return nil, err
	}
	c.key, c.cats = key, cats
	return cats, nil
}

func (d *stockTabData) loadCompany(gate, block string, extra StockExtraService) (CompanyView, error) {
	out := CompanyView{Block: block}
	cats, err := d.companyCatalog.get(gate, func() ([]CompanyCategory, error) {
		return extra.Company(d.sources.code)
	})
	if err != nil {
		out.CatalogError = stockReadError("F10 目录", err, d.offline)
		return out, nil
	}
	out.Categories = cats
	if strings.TrimSpace(block) == "" {
		return out, nil
	}
	content, err := extra.CompanyContent(d.sources.code, block)
	if err != nil {
		out.ContentError = stockReadError("F10 正文", err, d.offline)
		return out, nil
	}
	out.Content = content
	// 读回这个栏目上次保存的美化结果：重启之后还看得到，也能拿来判断
	// 原文是不是已经变了——变了，旧的方案就该被认出来是过期的。
	if d.beautifier != nil {
		saved, err := d.beautifier.F10BeautifySaved(d.sources.code, block)
		if err != nil {
			out.SavedError = stockReadError("F10 美化结果", err, d.offline)
		} else {
			out.Saved = saved
		}
	}
	return out, nil
}

// stockCompanyPanel is F10 公司: a searchable, highlighted catalogue on the
// left and a body card that scrolls on its own on the right.
func stockCompanyPanel(data *stockTabData) {
	tabColumn(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(10))).Children(func() {
			ui.Column().Style(style.Of(shellCardStyle, style.Width(260), style.Grow(0), style.MinHeight(0),
				style.AlignSelf(style.Stretch))).Children(func() {
				ui.Text("F10 栏目").Style(shellSectionTitle)
				ui.TextInput(data.sources.companySearch).Placeholder("搜索栏目").Label("搜索栏目")
				ui.Show(func() bool { return data.company.Get().CatalogError != "" }, func() {
					StatusBanner("blocked", func() string { return data.company.Get().CatalogError })
				})
				ui.Show(func() bool {
					v := data.company.Get()
					return v.CatalogError == "" && len(v.Categories) > 0
				}, func() {
					ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
						ui.For(func() []CompanyCategory {
							return filteredCompanyCategories(data.company.Get().Categories, data.sources.companySearch.Get())
						}, func(c CompanyCategory) string { return c.Filename + "/" + c.Name }, func(c CompanyCategory) {
							name := c.Name
							ui.Button(name).Style(style.Of(
								style.Width(style.Fill),
								style.Background(func() style.Color {
									if data.sources.block.Get() == name {
										return shell.Primary
									}
									return style.Transparent
								}),
							)).OnClick(func() {
								data.sources.block.Set(name)
							})
						})
					})
				})
				ui.Show(func() bool {
					v := data.company.Get()
					return v.CatalogError == "" && len(filteredCompanyCategories(v.Categories, data.sources.companySearch.Get())) == 0
				}, func() {
					noteCard("没有匹配的栏目。")
				})
			})
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0),
				shellCardStyle, style.AlignSelf(style.Stretch))).Children(func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
					ui.Text(func() string {
						block := data.company.Get().Block
						if block == "" {
							return "公司资料"
						}
						return block
					}).Style(shellSectionTitle)
					ui.Show(func() bool { return strings.TrimSpace(data.company.Get().Content.Text) != "" }, func() {
						ui.Button("复制全文").OnClick(func() {
							ui.Current().Clipboard().SetText(data.company.Peek().Content.Text)
						})
					})
					ui.Show(func() bool { return strings.TrimSpace(data.company.Get().Block) != "" }, func() {
						f10BeautifyButton(data)
						ui.Button("").OnClick(func() {
							data.sources.companyFullscreen.Set(true)
						}).Children(func() {
							ui.Icon(shell.IconFullscreen)
						})
					})
				})
				companyBodyArea(data)
			})
		})
	})
}

// companyBodyArea is the body of the F10 column that is showing: the switch
// between its two faces and the face itself. The F10 tab and the fullscreen
// view share it.
func companyBodyArea(data *stockTabData) {
	// 源数据与美化后之间可以切换：两个面讲的是同一栏目的内容，
	// 读者随时可以对照着看。
	ui.DynamicOn(func() string { return strings.TrimSpace(data.company.Get().Block) }, func(block string) {
		if block == "" {
			return
		}
		f10ViewSwitch(data, block)
	})
	ui.Show(func() bool { return f10ViewMode(data) == f10ViewSource }, func() {
		ui.Show(func() bool { return data.company.Get().ContentError != "" }, func() {
			StatusBanner("blocked", func() string { return data.company.Get().ContentError })
		})
		ui.Show(func() bool { return data.company.Get().Block == "" }, func() {
			noteCard("点一个栏目查看公司资料。")
		})
		ui.Show(func() bool {
			v := data.company.Get()
			return v.Block != "" && v.ContentError == "" && strings.TrimSpace(v.Content.Text) == ""
		}, func() {
			noteCard("这个栏目没有正文。")
		})
		ui.Show(func() bool {
			v := data.company.Get()
			return v.ContentError == "" && len(v.Content.Sections) > 0
		}, func() {
			// The body is made anew for every column: each column
			// has a scroll of its own, and keeps the place it was
			// left in.
			ui.DynamicOn(func() string { return data.company.Get().Block }, func(block string) {
				companyBody(data, block)
			})
		})
		ui.Show(func() bool { return data.company.Get().SavedError != "" }, func() {
			ui.Text(func() string { return data.company.Get().SavedError }).Style(shellMutedText)
		})
	})
	ui.Show(func() bool { return f10ViewMode(data) == f10ViewBeauty }, func() {
		f10BeautifyPanel(data)
	})
}

// stockCompanyFullscreen is the F10 column alone: it takes the place of the
// quote and the tabs and fills the page, until the reader leaves it.
func stockCompanyFullscreen(data *stockTabData) {
	tabColumn(func() {
		ui.Column().Style(style.Of(shellCardStyle, style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
				ui.Text(func() string {
					block := strings.TrimSpace(data.company.Get().Block)
					if block == "" {
						return "F10 · 全屏"
					}
					return data.sources.code + " · " + block
				}).Style(shellSectionTitle)
				ui.Show(func() bool { return strings.TrimSpace(data.company.Get().Content.Text) != "" }, func() {
					ui.Button("复制全文").OnClick(func() {
						ui.Current().Clipboard().SetText(data.company.Peek().Content.Text)
					})
				})
				ui.Show(func() bool { return strings.TrimSpace(data.company.Get().Block) != "" }, func() {
					f10BeautifyButton(data)
				})
				ui.Spacer()
				ui.Button("退出全屏").OnClick(func() {
					data.sources.companyFullscreen.Set(false)
				})
			})
			companyBodyArea(data)
		})
	})
}

// companyBody shows the sections of a block: a heading for each of them,
// a table for the tables TDX draws, and the lines of prose between them.
//
// The body scrolls on its own, and every column has a scroll of its own:
// one column does not move the other, and a column comes back to the place
// it was left in.
func companyBody(data *stockTabData, block string) {
	ui.ScrollView().TrackScroll(data.sources.companyScroll.of(block)).Style(style.Of(
		style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0),
	)).Children(func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.MinWidth(0), style.Gap(14))).Children(func() {
			ui.For(func() []companySectionRow {
				return companySectionRows(data.company.Get().Content.Sections)
			}, func(row companySectionRow) string { return row.key },
				func(row companySectionRow) { companySectionView(row.section) })
		})
	})
}

// companySectionRow is one section of a block with the place it takes in
// it: the sections of a block are shown one after the other, and the key
// of the list is that place.
type companySectionRow struct {
	key     string
	section CompanySection
}

func companySectionRows(sections []CompanySection) []companySectionRow {
	out := make([]companySectionRow, 0, len(sections))
	for i, section := range sections {
		out = append(out, companySectionRow{key: fmt.Sprintf("%d", i), section: section})
	}
	return out
}

// companySectionView shows one section of a block.
func companySectionView(section CompanySection) {
	switch section.Kind {
	case CompanySectionHeader:
		ui.Text(section.Title).Style(shellSectionTitle)
	case CompanySectionTable:
		companyTableView(section)
	case CompanySectionText:
		companyTextView(section.Text)
	}
}

// companyTextView shows a line of prose of a block. The markers TDX
// writes for the reader are dropped: the page has its own way of saying
// what a line is.
func companyTextView(text string) {
	text = companyProseText(text)
	if text == "" {
		return
	}
	ui.Text(text).Style(shellBodyText)
}

// companyProseText drops the markers TDX writes around prose: the star
// of the table of contents of the block, and the brackets of the
// sections it lists.
func companyProseText(text string) string {
	text = strings.TrimSpace(text)
	text = strings.TrimSpace(strings.TrimPrefix(text, "★"))
	text = strings.ReplaceAll(text, "】【", " · ")
	text = strings.ReplaceAll(text, "【", "")
	text = strings.ReplaceAll(text, "】", "")
	return strings.TrimSpace(text)
}

// companyCellText is the text of a cell of a table. TDX marks the head
// of a table with a symbol, which the name of a column does not need.
func companyCellText(text string) string {
	text = strings.TrimSpace(text)
	return strings.TrimSpace(strings.TrimPrefix(text, "●"))
}

// companyTableView shows a table of a block.
//
// A listing of labels and their values is shown as two columns of text, so
// that a value that runs long wraps under its label. A grid of figures is
// shown as a table of its own: the row that names the columns is its head,
// and the columns keep their width so that the figures line up.
func companyTableView(section CompanySection) {
	if len(section.Rows) == 0 {
		return
	}
	if section.Pairs {
		companyPairsView(section.Rows)
		return
	}
	companyGridView(section)
}

// companyPair is one label and its value, with the place it takes in the
// listing: the labels of a listing are not always different.
type companyPair struct {
	key   string
	label string
	value string
}

// companyPairsView shows a listing of labels and their values.
func companyPairsView(rows [][]string) {
	pairs := make([]companyPair, 0, len(rows))
	for i, row := range rows {
		pair := companyPair{key: fmt.Sprintf("%d", i)}
		if len(row) > 0 {
			pair.label = companyProseText(row[0])
		}
		if len(row) > 1 {
			pair.value = companyProseText(row[1])
		}
		pairs = append(pairs, pair)
	}
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(6))).Children(func() {
		ui.For(func() []companyPair { return pairs },
			func(pair companyPair) string { return pair.key },
			func(pair companyPair) {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
					ui.Text(pair.label).Style(style.Of(
						style.Width(companyLabelWidth),
						style.FontSize(shell.FontLabel),
						style.TextColor(shell.TextMuted),
					))
					ui.Text(pair.value).Style(style.Of(
						style.Width(style.Fill),
						style.FontSize(shell.FontBody),
						style.TextColor(shell.Text),
					))
				})
			})
	})
}

// companyGridRow is one row of a grid of figures, with the place it takes
// in the grid.
type companyGridRow struct {
	key   string
	cells []string
}

// companyGridView shows a grid of figures as a table.
//
// The table does not scroll on its own: the block around it scrolls as one
// document, so the reader has one scroll bar and not a table that scrolls
// inside a body that scrolls as well. A table wider than the panel keeps
// its own horizontal scroll bar.
func companyGridView(section CompanySection) {
	rows := make([]companyGridRow, 0, len(section.Rows))
	width := len(section.Header)
	for i, row := range section.Rows {
		if len(row) > width {
			width = len(row)
		}
		rows = append(rows, companyGridRow{key: fmt.Sprintf("%d", i), cells: row})
	}
	columns := make([]ui.TableColumn, 0, width)
	for i := 0; i < width; i++ {
		title := ""
		if i < len(section.Header) {
			title = companyCellText(section.Header[i])
		}
		columns = append(columns, ui.TableColumn{Title: title, ID: fmt.Sprintf("c%d", i)})
	}
	ui.Table(
		func() []companyGridRow { return rows },
		func(row companyGridRow) string { return row.key },
		columns,
		func(row companyGridRow, col int) {
			if col >= len(row.cells) {
				return
			}
			ui.Text(companyCellText(row.cells[col])).Style(style.Of(
				style.FontSize(shell.FontBody),
				style.TextColor(shell.Text),
			))
		},
	).RowHeight(0).ScrollbarAxes(true, false).Style(style.Of(
		style.Width(style.Fill),
		style.MinWidth(0),
	))
}

func filteredCompanyCategories(cats []CompanyCategory, query string) []CompanyCategory {
	needle := strings.TrimSpace(strings.ToLower(query))
	if needle == "" {
		return cats
	}
	out := make([]CompanyCategory, 0, len(cats))
	for _, cat := range cats {
		if strings.Contains(strings.ToLower(cat.Name), needle) || strings.Contains(strings.ToLower(cat.Filename), needle) {
			out = append(out, cat)
		}
	}
	return out
}
