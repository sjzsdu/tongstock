package desktop

// The helpers the AI assistant's tools share: reading the watchlist and
// the pools, turning what the model sent into what the app stores, and
// finding a pool by the name the user used.

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// watchlistStocks reads every stock of the watchlist.
func (f *Facade) watchlistStocks() ([]watchlist.WatchlistStock, error) {
	if f.watchlist == nil {
		return nil, fmt.Errorf("自选股存储不可用")
	}
	stocks, err := f.watchlist.GetAll()
	if err != nil {
		return nil, fmt.Errorf("读取自选股失败: %w", err)
	}
	return stocks, nil
}

// poolList reads every stock pool the user made.
func (f *Facade) poolList() ([]stockpool.StockPool, error) {
	if f.pools == nil {
		return nil, fmt.Errorf("股票池存储不可用")
	}
	pools, err := f.pools.GetAll()
	if err != nil {
		return nil, fmt.Errorf("读取股票池失败: %w", err)
	}
	return pools, nil
}

// findPoolByNameOrID finds a pool by the name or the id the user wrote.
func (f *Facade) findPoolByNameOrID(query string) (stockpool.StockPool, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return stockpool.StockPool{}, fmt.Errorf("请告诉我是哪个股票池")
	}
	pools, err := f.poolList()
	if err != nil {
		return stockpool.StockPool{}, err
	}
	for _, pool := range pools {
		if pool.ID == query {
			return pool, nil
		}
	}
	for _, pool := range pools {
		if strings.EqualFold(strings.TrimSpace(pool.Name), query) {
			return pool, nil
		}
	}
	names := make([]string, 0, len(pools))
	for _, pool := range pools {
		names = append(names, pool.Name)
	}
	if len(names) == 0 {
		return stockpool.StockPool{}, fmt.Errorf("还没有自建股票池，可以先创建一个")
	}
	return stockpool.StockPool{}, fmt.Errorf("没有找到股票池「%s」，现有的有：%s", query, strings.Join(names, "、"))
}

// poolFiltersFromArgs turns the filters the model sent into the filters
// the app stores. A condition it does not understand is refused: a pool
// that quietly means something else is worse than one that was refused.
func poolFiltersFromArgs(args map[string]any) (string, error) {
	raw, ok := args["filters"]
	if !ok || raw == nil {
		return "[]", nil
	}
	items, ok := raw.([]any)
	if !ok {
		return "", fmt.Errorf("筛选条件必须是数组")
	}
	filters := make([]stockpool.StockPoolFilter, 0, len(items))
	for index, item := range items {
		condition, ok := item.(map[string]any)
		if !ok {
			return "", fmt.Errorf("第 %d 个筛选条件的格式不对", index+1)
		}
		field := strings.TrimSpace(argString(condition, "field"))
		if field == "" {
			return "", fmt.Errorf("第 %d 个筛选条件没有写字段", index+1)
		}
		operator := strings.TrimSpace(argString(condition, "operator"))
		if operator == "" {
			operator = defaultPoolOperator(field)
		}
		if !poolOperatorKnown(field, operator) {
			return "", fmt.Errorf("第 %d 个筛选条件的运算符 %q 不适用于字段 %q", index+1, operator, field)
		}
		value, err := poolFilterValue(condition, field, operator)
		if err != nil {
			return "", fmt.Errorf("第 %d 个筛选条件：%w", index+1, err)
		}
		filters = append(filters, stockpool.StockPoolFilter{
			Field:    field,
			Operator: operator,
			Value:    value,
			Label:    strings.TrimSpace(argString(condition, "label")),
		})
	}
	return filtersJSON(filters), nil
}

// defaultPoolOperator is the operator a condition takes when the model
// left it out: a number is "at least", a name is "is".
func defaultPoolOperator(field string) string {
	switch field {
	case "marketCap", "price", "turnoverRate", "changePct":
		return "gte"
	case "exchange":
		return "eq"
	case "excludeST":
		return "eq"
	default:
		return "eq"
	}
}

// poolOperatorKnown says whether an operator fits a field.
func poolOperatorKnown(field, operator string) bool {
	switch field {
	case "marketCap", "price", "turnoverRate", "changePct":
		switch operator {
		case "between", "gt", "gte", "lt", "lte", "eq", "in":
			return true
		}
		return false
	case "exchange":
		return operator == "in" || operator == "eq"
	case "excludeST":
		return operator == "eq"
	case "code":
		return operator == "eq" || operator == "in"
	default:
		return false
	}
}

// poolFilterValue reads the value of a condition. A number field takes
// numbers, a name field takes strings, and the ST condition takes a
// boolean.
func poolFilterValue(condition map[string]any, field, operator string) (json.RawMessage, error) {
	switch field {
	case "marketCap", "price", "turnoverRate", "changePct":
		numbers, err := aiPoolFilterNumbers(condition["value"])
		if err != nil {
			return nil, err
		}
		if operator == "between" && len(numbers) < 2 {
			return nil, fmt.Errorf("between 需要两个数字（下限和上限）")
		}
		return json.Marshal(numbers)
	case "exchange":
		names := aiPoolFilterStrings(condition["value"])
		if len(names) == 0 {
			return nil, fmt.Errorf("需要填写交易所，如 sh")
		}
		return json.Marshal(names)
	case "excludeST":
		value := true
		if raw, ok := condition["value"]; ok {
			switch v := raw.(type) {
			case bool:
				value = v
			case string:
				value = strings.EqualFold(strings.TrimSpace(v), "true")
			case float64:
				value = v != 0
			}
		}
		return json.Marshal(value)
	case "code":
		codes := aiPoolFilterStrings(condition["value"])
		if len(codes) == 0 {
			return nil, fmt.Errorf("需要填写股票代码")
		}
		return json.Marshal(codes)
	default:
		return nil, fmt.Errorf("不支持的筛选字段 %q", field)
	}
}

// aiPoolFilterNumbers reads the numbers of a condition. A single number is
// read as a list of one, so "大于 50" and "50 到 100" read alike.
func aiPoolFilterNumbers(raw any) ([]float64, error) {
	switch v := raw.(type) {
	case float64:
		return []float64{v}, nil
	case int:
		return []float64{float64(v)}, nil
	case []any:
		out := make([]float64, 0, len(v))
		for _, item := range v {
			number, ok := item.(float64)
			if !ok {
				return nil, fmt.Errorf("条件值必须是数字")
			}
			out = append(out, number)
		}
		return out, nil
	case []float64:
		return v, nil
	case string:
		text := strings.TrimSpace(v)
		if text == "" {
			return nil, fmt.Errorf("条件值不能为空")
		}
		var single float64
		if _, err := fmt.Sscanf(text, "%g", &single); err == nil {
			return []float64{single}, nil
		}
		return nil, fmt.Errorf("条件值 %q 不是数字", v)
	default:
		return nil, fmt.Errorf("条件值必须是数字")
	}
}

// aiPoolFilterStrings reads the names of a condition.
func aiPoolFilterStrings(raw any) []string {
	switch v := raw.(type) {
	case string:
		text := strings.TrimSpace(v)
		if text == "" {
			return nil
		}
		parts := strings.Split(text, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if text, ok := item.(string); ok {
				if text = strings.TrimSpace(text); text != "" {
					out = append(out, text)
				}
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(v))
		for _, text := range v {
			if text = strings.TrimSpace(text); text != "" {
				out = append(out, text)
			}
		}
		return out
	}
	return nil
}

// filtersJSON turns the filters into the JSON the pool is stored with.
func filtersJSON(filters []stockpool.StockPoolFilter) string {
	if len(filters) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(filters)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// mustJSON is the JSON of one value, "{}" when it cannot be written.
func mustJSON(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`""`)
	}
	return raw
}
