package desktop

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
)

// The conditions a stock pool filters by, and the controls that edit them.
// A condition is one row: a field, an operator and the value the field must
// have. Every condition of a pool must hold for a stock to enter it.

// poolFilterFieldChoices are the fields a condition can filter by, in the
// order the field select offers them. The local resolver ignores volumeRatio
// and board, so the editor does not offer them.
var poolFilterFieldChoices = []string{
	"marketCap", "price", "turnoverRate", "changePct", "pricePosition", "exchange", "excludeST",
}

// poolNumberOperators are the operators a numeric field takes.
var poolNumberOperators = []string{"gt", "gte", "lt", "lte", "eq", "between"}

// poolExchangeChoices are the exchanges a pool filters by, in the order the
// check box row shows them.
var poolExchangeChoices = []struct{ Code, Label string }{
	{"sh", "上海"},
	{"sz", "深圳"},
	{"bj", "北交所"},
}

// poolColumnHeader is the look of the small column names above the rows of
// the condition editor.
var poolColumnHeader = style.Of(
	style.FontSize(shell.FontMuted),
	style.TextColor(shell.TextMuted),
)

func poolFieldName(field string) string {
	switch field {
	case "marketCap":
		return "流通市值"
	case "price":
		return "价格"
	case "turnoverRate":
		return "换手率"
	case "changePct":
		return "涨跌幅"
	case "pricePosition":
		return "价格位置"
	case "exchange":
		return "交易所"
	case "excludeST":
		return "排除 ST"
	}
	return field
}

func poolFieldUnit(field string) string {
	switch field {
	case "marketCap":
		return "亿元"
	case "price":
		return "元"
	case "turnoverRate", "changePct", "pricePosition":
		return "%"
	}
	return ""
}

// poolFieldLabel is the name a field shows in the field select: the unit is
// in it, so the number the user types needs no extra explanation.
func poolFieldLabel(field string) string {
	if unit := poolFieldUnit(field); unit != "" {
		return poolFieldName(field) + "（" + unit + "）"
	}
	return poolFieldName(field)
}

func poolFieldNumeric(field string) bool {
	switch field {
	case "marketCap", "price", "turnoverRate", "changePct", "pricePosition":
		return true
	}
	return false
}

func poolOperatorChoices(field string) []string {
	if poolFieldNumeric(field) {
		return poolNumberOperators
	}
	if field == "exchange" {
		return []string{"in"}
	}
	return []string{"eq"}
}

func poolOperatorLabel(op string) string {
	switch op {
	case "gt":
		return "大于"
	case "gte":
		return "大于等于"
	case "lt":
		return "小于"
	case "lte":
		return "小于等于"
	case "eq":
		return "等于"
	case "between":
		return "介于"
	case "in":
		return "包含"
	}
	return op
}

func poolOperatorSymbol(op string) string {
	switch op {
	case "gt":
		return ">"
	case "gte":
		return "≥"
	case "lt":
		return "<"
	case "lte":
		return "≤"
	case "eq":
		return "="
	case "between":
		return "~"
	case "in":
		return "属于"
	}
	return op
}

func poolValuePlaceholder(field string) string {
	switch field {
	case "marketCap":
		return "例如 100"
	case "price":
		return "例如 20"
	case "turnoverRate":
		return "例如 5"
	case "changePct":
		return "例如 2"
	case "pricePosition":
		return "例如 30"
	}
	return "数值"
}

// poolFilterRow is one condition the editor edits. The controls of a row own
// signals, so the row keeps its text while the user types in it.
type poolFilterRow struct {
	seq      int
	field    *ui.Signal[string]
	operator *ui.Signal[string]
	value    *ui.Signal[string]
	value2   *ui.Signal[string]
	days     *ui.Signal[string]
	exchange map[string]*ui.Signal[bool]
}

func newPoolFilterRow(seq int) *poolFilterRow {
	return &poolFilterRow{
		seq:      seq,
		field:    ui.NewSignal("marketCap"),
		operator: ui.NewSignal("gt"),
		value:    ui.NewSignal(""),
		value2:   ui.NewSignal(""),
		days:     ui.NewSignal("60"),
		exchange: map[string]*ui.Signal[bool]{
			"sh": ui.NewSignal(true),
			"sz": ui.NewSignal(true),
			"bj": ui.NewSignal(true),
		},
	}
}

// setExchanges checks the exchanges codes names and no other, so an edited
// pool starts with the exchanges it was saved with.
func (r *poolFilterRow) setExchanges(codes []string) {
	on := make(map[string]bool, len(codes))
	for _, code := range codes {
		on[strings.ToLower(strings.TrimSpace(code))] = true
	}
	for _, ex := range poolExchangeChoices {
		if sig := r.exchange[ex.Code]; sig != nil {
			sig.Set(on[ex.Code])
		}
	}
}

// poolFilterRowsFromJSON reads the saved conditions of a pool into rows the
// editor shows. Conditions the local resolver has no field for are left out.
func poolFilterRowsFromJSON(raw string, nextSeq func() int) []*poolFilterRow {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var filters []stockpool.StockPoolFilter
	if err := json.Unmarshal([]byte(raw), &filters); err != nil {
		return nil
	}
	var rows []*poolFilterRow
	for _, f := range filters {
		row := newPoolFilterRow(nextSeq())
		switch f.Field {
		case "marketCap", "price", "turnoverRate", "changePct", "pricePosition":
			row.field.Set(f.Field)
			if op := strings.TrimSpace(f.Operator); op != "" {
				row.operator.Set(op)
			}
			if f.Field == "pricePosition" {
				days := f.Days
				if days <= 0 {
					days = 60
				}
				row.days.Set(strconv.Itoa(days))
			}
			nums := poolFilterNumbers(f.Value)
			if len(nums) > 0 {
				row.value.Set(poolFormatNumber(nums[0]))
			}
			if len(nums) > 1 {
				row.value2.Set(poolFormatNumber(nums[1]))
			}
		case "exchange":
			row.field.Set("exchange")
			row.operator.Set("in")
			row.setExchanges(poolFilterStrings(f.Value))
		case "excludeST":
			var on bool
			if err := json.Unmarshal(f.Value, &on); err != nil || !on {
				continue
			}
			row.field.Set("excludeST")
			row.operator.Set("eq")
		default:
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

func poolFilterNumbers(raw json.RawMessage) []float64 {
	var single float64
	if err := json.Unmarshal(raw, &single); err == nil {
		return []float64{single}
	}
	var many []float64
	if err := json.Unmarshal(raw, &many); err == nil {
		return many
	}
	return nil
}

func poolFilterStrings(raw json.RawMessage) []string {
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return []string{single}
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		return many
	}
	return nil
}

func poolFormatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// poolFiltersFromRows turns the rows of the editor back into the JSON array
// the pool stores, and says what is missing when a row is not filled in.
// Empty rows give an empty string: a pool without conditions.
func poolFiltersFromRows(rows []*poolFilterRow) (string, error) {
	filters := make([]stockpool.StockPoolFilter, 0, len(rows))
	for i, r := range rows {
		field := r.field.Peek()
		f := stockpool.StockPoolFilter{Field: field}
		switch field {
		case "excludeST":
			f.Operator = "eq"
			f.Value = json.RawMessage("true")
		case "exchange":
			var codes []string
			for _, ex := range poolExchangeChoices {
				if sig := r.exchange[ex.Code]; sig != nil && sig.Peek() {
					codes = append(codes, ex.Code)
				}
			}
			if len(codes) == 0 {
				return "", fmt.Errorf("第 %d 个条件（交易所）至少选择一个交易所", i+1)
			}
			raw, _ := json.Marshal(codes)
			f.Operator = "in"
			f.Value = raw
		default:
			op := r.operator.Peek()
			if op == "between" {
				lo, err := strconv.ParseFloat(strings.TrimSpace(r.value.Peek()), 64)
				if err != nil {
					return "", fmt.Errorf("第 %d 个条件（%s）的下限请填写数字", i+1, poolFieldName(field))
				}
				hi, err := strconv.ParseFloat(strings.TrimSpace(r.value2.Peek()), 64)
				if err != nil {
					return "", fmt.Errorf("第 %d 个条件（%s）的上限请填写数字", i+1, poolFieldName(field))
				}
				if lo > hi {
					return "", fmt.Errorf("第 %d 个条件（%s）的下限不能大于上限", i+1, poolFieldName(field))
				}
				raw, _ := json.Marshal([]float64{lo, hi})
				f.Operator = op
				f.Value = raw
			} else {
				v, err := strconv.ParseFloat(strings.TrimSpace(r.value.Peek()), 64)
				if err != nil {
					return "", fmt.Errorf("第 %d 个条件（%s）请填写数字", i+1, poolFieldName(field))
				}
				raw, _ := json.Marshal(v)
				f.Operator = op
				f.Value = raw
			}
		}
		if field == "pricePosition" {
			d, _ := strconv.Atoi(strings.TrimSpace(r.days.Peek()))
			if d <= 0 {
				d = 60
			}
			f.Days = d
		}
		filters = append(filters, f)
	}
	if len(filters) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(filters)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// poolFilterSummary writes the conditions of the editor as one line in
// Chinese, so the user can read what the pool holds before saving it.
func poolFilterSummary(rows []*poolFilterRow) string {
	if len(rows) == 0 {
		return "未设置条件：股票池包含全部股票。"
	}
	parts := make([]string, 0, len(rows))
	for _, r := range rows {
		field := r.field.Get()
		op := r.operator.Get()
		switch field {
		case "excludeST":
			parts = append(parts, "排除 ST 股票")
		case "exchange":
			var labels []string
			for _, ex := range poolExchangeChoices {
				if sig := r.exchange[ex.Code]; sig != nil && sig.Get() {
					labels = append(labels, ex.Label)
				}
			}
			if len(labels) == 0 {
				parts = append(parts, "交易所（未选择）")
			} else {
				parts = append(parts, "交易所属于 "+strings.Join(labels, "、"))
			}
		default:
			v := strings.TrimSpace(r.value.Get())
			if v == "" {
				v = "?"
			}
			unit := poolFieldUnit(field)
			name := poolFieldName(field)
			if field == "pricePosition" {
				days := strings.TrimSpace(r.days.Get())
				if days == "" {
					days = "60"
				}
				name = fmt.Sprintf("价格位置（%s日）", days)
			}
			if op == "between" {
				v2 := strings.TrimSpace(r.value2.Get())
				if v2 == "" {
					v2 = "?"
				}
				parts = append(parts, fmt.Sprintf("%s 介于 %s~%s %s", name, v, v2, unit))
			} else {
				parts = append(parts, fmt.Sprintf("%s %s %s %s", name, poolOperatorSymbol(op), v, unit))
			}
		}
	}
	return "条件：" + strings.Join(parts, " 且 ")
}

// poolFilterSummaryFromJSON writes the stored conditions of a pool in
// Chinese, so the detail page can show them without opening the editor.
func poolFilterSummaryFromJSON(raw string) string {
	var filters []stockpool.StockPoolFilter
	if trimmed := strings.TrimSpace(raw); trimmed != "" && trimmed != "[]" {
		if err := json.Unmarshal([]byte(trimmed), &filters); err != nil {
			return "条件无法解析"
		}
	}
	if len(filters) == 0 {
		return "未设置条件：股票池包含全部股票。"
	}
	parts := make([]string, 0, len(filters))
	for _, f := range filters {
		switch f.Field {
		case "excludeST":
			var on bool
			if err := json.Unmarshal(f.Value, &on); err == nil && on {
				parts = append(parts, "排除 ST 股票")
			}
		case "exchange":
			labels := make([]string, 0, len(poolExchangeChoices))
			for _, code := range poolFilterStrings(f.Value) {
				label := code
				for _, ex := range poolExchangeChoices {
					if ex.Code == strings.ToLower(strings.TrimSpace(code)) {
						label = ex.Label
					}
				}
				labels = append(labels, label)
			}
			if len(labels) == 0 {
				parts = append(parts, "交易所（未选择）")
			} else {
				parts = append(parts, "交易所属于 "+strings.Join(labels, "、"))
			}
		case "marketCap", "price", "turnoverRate", "changePct", "pricePosition":
			nums := poolFilterNumbers(f.Value)
			unit := poolFieldUnit(f.Field)
			op := strings.TrimSpace(f.Operator)
			name := poolFieldName(f.Field)
			if f.Field == "pricePosition" {
				days := f.Days
				if days <= 0 {
					days = 60
				}
				name = fmt.Sprintf("价格位置（%d日）", days)
			}
			if op == "between" && len(nums) >= 2 {
				parts = append(parts, fmt.Sprintf("%s 介于 %s~%s %s",
					name, poolFormatNumber(nums[0]), poolFormatNumber(nums[1]), unit))
			} else if len(nums) >= 1 {
				parts = append(parts, fmt.Sprintf("%s %s %s %s",
					name, poolOperatorSymbol(op), poolFormatNumber(nums[0]), unit))
			}
		default:
			parts = append(parts, poolFieldName(f.Field))
		}
	}
	if len(parts) == 0 {
		return "未设置条件：股票池包含全部股票。"
	}
	return "条件：" + strings.Join(parts, " 且 ")
}

// poolFormField is one text field of the pool dialog: the name of the field
// above the input that takes it, with a name of its own for assistive
// technology and the UI tests.
func poolFormField(label, accessible, placeholder string, value *ui.Signal[string]) {
	ui.Column().Style(style.Of(style.Grow(1), style.MinWidth(160), style.Gap(4))).Children(func() {
		ui.Text(label).Style(shellMutedText)
		ui.TextInput(value).Placeholder(placeholder).Label(accessible).Style(style.Width(style.Fill))
	})
}

// poolConditionEditor is the conditions section of the pool dialog: the
// heading, the add button, one row per condition and the summary that reads
// the conditions back in Chinese.
func poolConditionEditor(rows *ui.Signal[[]*poolFilterRow], addRow func(), removeRow func(int)) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8))).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
			ui.Text("筛选条件").Style(shellSectionTitle)
			ui.Spacer()
			ui.Button("添加条件").OnClick(addRow)
		})
		ui.Text("所有条件必须同时满足才会进入股票池；不添加条件表示包含全部股票。").Style(shellMutedText)
		ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8))).Children(func() {
				ui.Text("字段").Style(poolColumnHeader).Style(style.Width(150))
				ui.Text("关系").Style(poolColumnHeader).Style(style.Width(120))
				ui.Text("数值").Style(poolColumnHeader)
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.MaxHeight(240))).Children(func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8))).Children(func() {
					ui.For(rows, func(r *poolFilterRow) int { return r.seq }, func(r *poolFilterRow) {
						poolConditionRow(r, removeRow)
					})
				})
			})
		})
		ui.Text(func() string { return poolFilterSummary(rows.Get()) }).Style(shellMutedText)
	})
}

// poolConditionRow is one condition: the field, the operator that fits it,
// the value the field is compared with, and the button that removes it.
func poolConditionRow(r *poolFilterRow, remove func(int)) {
	// The operator follows the field: a numeric field takes the numeric
	// operators, an exchange takes a set of exchanges, and 排除 ST has
	// nothing to compare.
	ui.Watch(r.field.Get, func(field, _ string) {
		ops := poolOperatorChoices(field)
		op := r.operator.Peek()
		valid := false
		for _, o := range ops {
			if o == op {
				valid = true
				break
			}
		}
		if !valid {
			r.operator.Set(ops[0])
		}
	})
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(shell.Space8),
		style.Align(style.Center),
		style.Wrap(true),
	)).Children(func() {
		ui.SelectNamed(r.field, poolFilterFieldChoices, poolFieldLabel).
			Label(fmt.Sprintf("条件字段 %d", r.seq)).
			Style(style.Width(150))
		ui.Show(func() bool { return poolFieldNumeric(r.field.Get()) }, func() {
			ui.SelectNamed(r.operator, func() []string { return poolOperatorChoices(r.field.Get()) }, poolOperatorLabel).
				Label(fmt.Sprintf("条件关系 %d", r.seq)).
				Style(style.Width(120))
		}, func() {
			ui.Text(func() string {
				if r.field.Get() == "exchange" {
					return "属于其一"
				}
				return "剔除"
			}).Style(style.Of(shellMutedText, style.Width(120)))
		})
		ui.Show(func() bool { return poolFieldNumeric(r.field.Get()) }, func() {
			ui.Row().Style(style.Of(style.Gap(6), style.Align(style.Center))).Children(func() {
				ui.Show(func() bool { return r.field.Get() == "pricePosition" }, func() {
					ui.TextInput(r.days).
						Placeholder("60").
						Label(fmt.Sprintf("条件天数 %d", r.seq)).
						Style(style.Width(70))
					ui.Text("日").Style(shellMutedText)
				})
				ui.TextInput(r.value).
					Placeholder(poolValuePlaceholder(r.field.Get())).
					Label(fmt.Sprintf("条件数值 %d", r.seq)).
					Style(style.Width(110))
				ui.Show(func() bool { return r.operator.Get() == "between" }, func() {
					ui.Text("至").Style(shellMutedText)
					ui.TextInput(r.value2).
						Placeholder("上限").
						Label(fmt.Sprintf("条件上限 %d", r.seq)).
						Style(style.Width(110))
				})
			})
		})
		ui.Show(func() bool { return r.field.Get() == "exchange" }, func() {
			ui.Row().Style(style.Of(style.Gap(12), style.Align(style.Center))).Children(func() {
				for _, ex := range poolExchangeChoices {
					ui.Checkbox(r.exchange[ex.Code], ex.Label)
				}
			})
		})
		ui.Show(func() bool { return r.field.Get() == "excludeST" }, func() {
			ui.Text("只保留非 ST 股票").Style(shellMutedText)
		})
		ui.Button("移除").
			Label(fmt.Sprintf("移除条件 %d", r.seq)).
			OnClick(func() { remove(r.seq) })
	})
}
