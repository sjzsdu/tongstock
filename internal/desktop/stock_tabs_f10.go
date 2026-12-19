package desktop

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// CompanyView keeps the catalogue and the chosen body in one read model so
// that a failed directory read does not hide a body that is already loaded,
// and vice versa.
type CompanyView struct {
	Block        string
	Categories   []CompanyCategory
	Content      string
	CatalogError string
	ContentError string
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

func (c *companyCatalogCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.key, c.cats = "", nil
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
	return out, nil
}

// stockCompanyPanel is F10 公司: a searchable, highlighted catalogue on the
// left and a body card that scrolls on its own on the right.
func stockCompanyPanel(data *stockTabData) {
	tabColumn(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(10))).Children(func() {
			ui.Column().Style(style.Of(shellCardStyle, style.Width(260), style.Grow(0), style.MinHeight(0))).Children(func() {
				ui.Text("F10 栏目").Style(shellSectionTitle)
				ui.TextInput(data.sources.companySearch).Placeholder("搜索栏目").Label("搜索栏目")
				ui.Show(func() bool { return data.company.Get().CatalogError != "" }, func() {
					ui.Text(func() string { return data.company.Get().CatalogError }).Style(shellErrorText)
				})
				ui.Show(func() bool {
					v := data.company.Get()
					return v.CatalogError == "" && len(v.Categories) > 0
				}, func() {
					ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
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
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.MinHeight(0), shellCardStyle)).Children(func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
						ui.Text(func() string {
							block := data.company.Get().Block
							if block == "" {
								return "公司资料"
							}
							return block
						}).Style(shellSectionTitle)
						ui.Show(func() bool { return strings.TrimSpace(data.company.Get().Content) != "" }, func() {
						ui.Button("复制全文").OnClick(func() {
							ui.Current().Clipboard().SetText(data.company.Peek().Content)
						})
					})
				})
				ui.Show(func() bool { return data.company.Get().ContentError != "" }, func() {
					ui.Text(func() string { return data.company.Get().ContentError }).Style(shellErrorText)
				})
				ui.Show(func() bool { return data.company.Get().Block == "" }, func() {
					noteCard("点一个栏目查看公司资料。")
				})
				ui.Show(func() bool {
					v := data.company.Get()
					return v.Block != "" && v.ContentError == "" && strings.TrimSpace(v.Content) == ""
				}, func() {
					noteCard("这个栏目没有正文。")
				})
				ui.Show(func() bool {
					v := data.company.Get()
					return v.ContentError == "" && strings.TrimSpace(v.Content) != ""
				}, func() {
					ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1))).Children(func() {
						ui.For(func() []string { return companyParagraphs(data.company.Get().Content) },
							func(paragraph string) string { return paragraph },
							func(paragraph string) {
								ui.Text(paragraph).Style(shellBodyText)
							})
					})
				})
			})
		})
	})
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

func companyParagraphs(content string) []string {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	paragraphs := make([]string, 0, 8)
	for _, part := range strings.Split(normalized, "\n\n") {
		if text := strings.TrimSpace(part); text != "" {
			paragraphs = append(paragraphs, text)
		}
	}
	return paragraphs
}
