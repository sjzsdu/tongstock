package desktop

// The AI assistant's façade: the sessions the user has with the
// assistant, and the tools it may call to act in the app.
//
// The assistant never touches storage. It calls the same facade methods
// the pages call — AddWatchlist, AddReviewStock, SavePool — so a stock
// the assistant adds lands in the same place, under the same write lock,
// and shows up in the same page as one the user added by hand.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
)

// AIService is what the AI assistant page asks for. It is an interface so
// that the page can be built and tested without a kernel.
type AIService interface {
	// AIConfig says whether the assistant may run and what it would use.
	AIConfig() AIConfig
	// AISessions returns the conversations, newest first.
	AISessions(ctx context.Context) ([]AISessionView, error)
	// AISession reads one conversation back.
	AISession(ctx context.Context, id string) (AISessionView, error)
	// AIStartSession makes a new conversation.
	AIStartSession(ctx context.Context, title string) (AISessionView, error)
	// AIDeleteSession removes a conversation.
	AIDeleteSession(ctx context.Context, id string) error
	// AISend runs one turn of a conversation and reports what happens as
	// it happens. The images are the pictures the user gave with the
	// text, as the paths they were saved in.
	AISend(ctx context.Context, id, text string, images []string) (<-chan AIEvent, error)
	// AIAvailable says whether the assistant may act on the user's data
	// right now: the model must be configured, and the kernel must be
	// able to write.
	AIAvailable() bool
}

// AIConfig is what the assistant would run with, and why it may not.
type AIConfig struct {
	// Available says whether the assistant may run.
	Available bool
	// Reason is why it may not, "" when it may.
	Reason string
	// Provider, Model and Timeout are the resolved configuration.
	Provider string
	Model    string
	Timeout  string
	// APIKeyEnv is the name of the variable holding the key, and
	// KeyPresent whether it holds a value. The value itself never
	// appears here.
	APIKeyEnv  string
	KeyPresent bool
	// Offline reports the kernel's cache-only fallback.
	Offline bool
}

// AISessionView is one conversation as the page shows it.
type AISessionView struct {
	ID        string
	Title     string
	Agent     string
	Model     string
	Messages  []AISessionMessage
	CreatedAt time.Time
	UpdatedAt time.Time
}

// AISessionMessage is one message of a conversation as the page shows it.
type AISessionMessage struct {
	ID      string
	Role    string
	Content string
	// Images are the pictures the user gave with this message, as the
	// paths they were saved in.
	Images []string
	Calls  []AISessionCall
}

// AISessionCall is one tool call of a conversation as the page shows it.
type AISessionCall struct {
	ID     string
	Name   string
	Title  string
	Detail string
	Status string
	Result string
	Error  string
}

// AIEvent is one thing that happens during a turn. The page follows them
// to keep the conversation alive.
type AIEvent struct {
	// Kind is what happened: "text", "tool", "done" or "error".
	Kind string
	// Text is the text the assistant produced.
	Text string
	// Call is the tool call the event is about.
	Call AISessionCall
	// Err is why the turn failed, when it did.
	Err string
}

// AIEvent kinds.
const (
	AIEventText = "text"
	// AIEventConfirm is a destructive call that waits for the user’s word.
	AIEventConfirm = "confirm"
	AIEventTool    = "tool"
	AIEventDone    = "done"
	AIEventErr     = "error"
)

// aiToolCatalog builds the tools the assistant may call. Every handler
// goes through the facade, so the assistant's writes are the app's
// writes.
func (f *Facade) aiToolCatalog() *aisession.Catalog {
	catalog := aisession.NewCatalog()
	tools := []aisession.Tool{
		{
			Name:        "add_watchlist",
			Title:       "加入自选股",
			Description: "把一只股票加入自选股。可以指定分组（不指定则放进 default）和备注。适用于用户说「把 X 加入自选」「关注一下 X」「把 X 存起来」这类请求。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"code":{"type":"string","description":"股票代码或简称，如 600519 / 贵州茅台"},"group":{"type":"string","description":"分组名称，如 核心池；不填则用 default"},"note":{"type":"string","description":"备注，如 金叉突破"}},"required":["code"]}`),
			Permission:  aisession.PermWrite,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				code := strings.TrimSpace(argString(args, "code"))
				if code == "" {
					return aisession.Result{}, fmt.Errorf("请告诉我加入哪只股票（代码或简称）")
				}
				group := strings.TrimSpace(argString(args, "group"))
				note := strings.TrimSpace(argString(args, "note"))
				stock, err := f.AddWatchlist(code, "", group, note)
				if err != nil {
					return aisession.Result{}, err
				}
				return aisession.Result{
					Summary: fmt.Sprintf("已把 %s %s 加入自选股（分组 %s）", stock.Code, stock.Name, groupOf(stock.Group)),
					Data:    map[string]any{"code": stock.Code, "name": stock.Name, "group": stock.Group, "note": stock.Note},
				}, nil
			},
		},
		{
			Name:        "remove_watchlist",
			Title:       "移出自选股",
			Description: "把一只股票从自选股里移除。这会删除用户自己的记录，需要用户确认后才执行。适用于用户说「把 X 从自选删掉」。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"code":{"type":"string","description":"股票代码或简称"}},"required":["code"]}`),
			Permission:  aisession.PermDestructive,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				code := strings.TrimSpace(argString(args, "code"))
				if code == "" {
					return aisession.Result{}, fmt.Errorf("请告诉我要移出哪只股票")
				}
				normalized, err := f.resolveWatchlistCode(code)
				if err != nil {
					return aisession.Result{}, err
				}
				if err := f.RemoveWatchlist(normalized); err != nil {
					return aisession.Result{}, err
				}
				return aisession.Result{
					Summary: fmt.Sprintf("已把 %s 移出自选股", normalized),
					Data:    map[string]any{"code": normalized},
				}, nil
			},
		},
		{
			Name:        "add_review_stock",
			Title:       "加入今日复盘",
			Description: "把一只股票加入某个交易日的复盘记录，用来跟踪它之后的表现。日期不填就用最近一个交易日；加入价不填就取当天收盘价。适用于用户说「把 X 加入今日复盘」「记一下 X，我要看它后面涨跌」。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"code":{"type":"string","description":"股票代码或简称"},"date":{"type":"string","description":"交易日 YYYY-MM-DD，不填则用最近交易日"},"price":{"type":"number","description":"加入价，不填则取当天收盘价"},"note":{"type":"string","description":"来源或备注，如 金叉突破"}},"required":["code"]}`),
			Permission:  aisession.PermWrite,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				code := strings.TrimSpace(argString(args, "code"))
				if code == "" {
					return aisession.Result{}, fmt.Errorf("请告诉我加入哪只股票（代码或简称）")
				}
				date := strings.TrimSpace(argString(args, "date"))
				note := strings.TrimSpace(argString(args, "note"))
				price, hasPrice := argFloat(args, "price")
				if !hasPrice {
					price = 0
				}
				stock, err := f.AddReviewStock(ctx.Ctx, date, code, price, note)
				if err != nil {
					return aisession.Result{}, err
				}
				return aisession.Result{
					Summary: fmt.Sprintf("已把 %s %s 加入 %s 的复盘记录（加入价 %.2f）", stock.Code, stock.Name, stock.Date, stock.AddedPrice),
					Data:    map[string]any{"code": stock.Code, "name": stock.Name, "date": stock.Date, "added_price": stock.AddedPrice},
				}, nil
			},
		},
		{
			Name:        "remove_review_stock",
			Title:       "移出复盘记录",
			Description: "把一只股票从某个交易日的复盘记录里移除。需要用户确认后才执行。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"code":{"type":"string","description":"股票代码"},"date":{"type":"string","description":"交易日 YYYY-MM-DD，不填则用最近交易日"}},"required":["code"]}`),
			Permission:  aisession.PermDestructive,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				code := strings.TrimSpace(argString(args, "code"))
				if code == "" {
					return aisession.Result{}, fmt.Errorf("请告诉我要移出哪只股票")
				}
				date := strings.TrimSpace(argString(args, "date"))
				if err := f.RemoveReviewStock(ctx.Ctx, date, code); err != nil {
					return aisession.Result{}, err
				}
				return aisession.Result{
					Summary: fmt.Sprintf("已把 %s 移出复盘记录", code),
					Data:    map[string]any{"code": code, "date": date},
				}, nil
			},
		},
		{
			Name:        "create_pool",
			Title:       "创建股票池",
			Description: "创建一个新的股票池，并给它设定筛选条件。股票池按条件从本地证券主数据里实时算出成分股。条件字段可选 marketCap（流通市值，亿元）、price（现价）、turnoverRate（换手率%）、changePct（涨跌幅%）、exchange（交易所 sh/sz/bj）、excludeST（排除ST）；数值字段的运算符可选 gt/gte/lt/lte/eq/between/in。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"name":{"type":"string","description":"股票池名称"},"description":{"type":"string","description":"股票池说明"},"filters":{"type":"array","description":"筛选条件数组，每项含 field、operator、value","items":{"type":"object","properties":{"field":{"type":"string"},"operator":{"type":"string"},"value":{"type":"array","items":{"type":"number"}}},"required":["field"]}}},"required":["name"]}`),
			Permission:  aisession.PermWrite,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				name := strings.TrimSpace(argString(args, "name"))
				if name == "" {
					return aisession.Result{}, fmt.Errorf("请给股票池起个名字")
				}
				description := strings.TrimSpace(argString(args, "description"))
				filters, err := poolFiltersFromArgs(args)
				if err != nil {
					return aisession.Result{}, err
				}
				pool, err := f.SavePool(PoolInput{
					Name:        name,
					Description: description,
					Filters:     filters,
				})
				if err != nil {
					return aisession.Result{}, err
				}
				return aisession.Result{
					Summary: fmt.Sprintf("已创建股票池「%s」（%d 个筛选条件）", pool.Name, len(pool.Filters)),
					Data:    map[string]any{"id": pool.ID, "name": pool.Name, "filters": len(pool.Filters)},
				}, nil
			},
		},
		{
			Name:        "add_pool_stock",
			Title:       "把股票加入股票池",
			Description: "把一只股票加入已有的股票池。股票池的成分股由条件算出，所以这只股票需要满足该池的条件才能真正出现在里面；本工具会检查并说明结果。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"pool":{"type":"string","description":"股票池名称或 ID"},"code":{"type":"string","description":"股票代码或简称"}},"required":["pool","code"]}`),
			Permission:  aisession.PermWrite,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				poolName := strings.TrimSpace(argString(args, "pool"))
				code := strings.TrimSpace(argString(args, "code"))
				if poolName == "" || code == "" {
					return aisession.Result{}, fmt.Errorf("请告诉我要加入哪个股票池、哪只股票")
				}
				normalized, err := f.resolveWatchlistCode(code)
				if err != nil {
					return aisession.Result{}, err
				}
				pool, err := f.findPoolByNameOrID(poolName)
				if err != nil {
					return aisession.Result{}, err
				}
				detail, err := f.PoolDetail(pool.ID)
				if err != nil {
					return aisession.Result{}, err
				}
				for _, member := range detail.Members {
					if member.Code == normalized {
						return aisession.Result{
							Summary: fmt.Sprintf("%s %s 已经在股票池「%s」里", normalized, member.Name, pool.Name),
							Data:    map[string]any{"pool": pool.Name, "code": normalized, "added": false},
						}, nil
					}
				}
				// 成分股由条件算出，因此「加入」是把这条代码写进池的
				// 条件里：一条 code 等于该代码的条件。
				filters := append([]stockpool.StockPoolFilter{}, pool.Filters...)
				filters = append(filters, stockpool.StockPoolFilter{
					Field:    "code",
					Operator: "eq",
					Value:    mustJSON(normalized),
					Label:    normalized,
				})
				updated, err := f.SavePool(PoolInput{
					ID:          pool.ID,
					Name:        pool.Name,
					Description: pool.Description,
					BlockFile:   pool.BlockFile,
					BlockName:   pool.BlockName,
					Filters:     filtersJSON(filters),
				})
				if err != nil {
					return aisession.Result{}, err
				}
				return aisession.Result{
					Summary: fmt.Sprintf("已把 %s 加入股票池「%s」", normalized, updated.Name),
					Data:    map[string]any{"pool": updated.Name, "code": normalized, "added": true},
				}, nil
			},
		},
		{
			Name:        "delete_pool",
			Title:       "删除股票池",
			Description: "删除一个股票池。这会删掉用户自己建的池子，需要用户确认后才执行。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"pool":{"type":"string","description":"股票池名称或 ID"}},"required":["pool"]}`),
			Permission:  aisession.PermDestructive,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				poolName := strings.TrimSpace(argString(args, "pool"))
				if poolName == "" {
					return aisession.Result{}, fmt.Errorf("请告诉我要删除哪个股票池")
				}
				pool, err := f.findPoolByNameOrID(poolName)
				if err != nil {
					return aisession.Result{}, err
				}
				if err := f.DeletePool(pool.ID); err != nil {
					return aisession.Result{}, err
				}
				return aisession.Result{
					Summary: fmt.Sprintf("已删除股票池「%s」", pool.Name),
					Data:    map[string]any{"id": pool.ID, "name": pool.Name},
				}, nil
			},
		},
		{
			Name:        "search_stock",
			Title:       "查找股票",
			Description: "按代码或简称查找股票，返回它的代码、名称和最新价。在动手之前先用它确认用户说的是哪只股票。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"代码或简称，如 600519 或 茅台"}},"required":["query"]}`),
			Permission:  aisession.PermRead,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				query := strings.TrimSpace(argString(args, "query"))
				if query == "" {
					return aisession.Result{}, fmt.Errorf("请告诉我要查什么")
				}
				hits, err := f.SearchStocks(ctx.Ctx, query)
				if err != nil {
					return aisession.Result{}, err
				}
				if len(hits) == 0 {
					return aisession.Result{
						Summary: fmt.Sprintf("没有找到与「%s」匹配的股票", query),
						Data:    map[string]any{"matches": []any{}},
					}, nil
				}
				names := make([]string, 0, len(hits))
				items := make([]map[string]any, 0, len(hits))
				for _, hit := range hits {
					names = append(names, hit.Code+" "+hit.Name)
					items = append(items, map[string]any{"code": hit.Code, "name": hit.Name, "exchange": hit.Exchange})
				}
				return aisession.Result{
					Summary: fmt.Sprintf("找到 %d 只匹配「%s」的股票：%s", len(hits), query, strings.Join(names, "、")),
					Data:    map[string]any{"matches": items},
				}, nil
			},
		},
		{
			Name:        "list_watchlist",
			Title:       "查看自选股",
			Description: "列出自选股里的股票，可以按分组过滤。在回答「我的自选有哪些」之前先查它。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"group":{"type":"string","description":"分组名称，不填则列出全部"}}}`),
			Permission:  aisession.PermRead,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				group := strings.TrimSpace(argString(args, "group"))
				stocks, err := f.watchlistStocks()
				if err != nil {
					return aisession.Result{}, err
				}
				items := make([]map[string]any, 0, len(stocks))
				for _, stock := range stocks {
					if group != "" && stock.Group != group {
						continue
					}
					items = append(items, map[string]any{"code": stock.Code, "name": stock.Name, "group": stock.Group, "note": stock.Note})
				}
				if len(items) == 0 {
					word := "自选股还是空的"
					if group != "" {
						word = fmt.Sprintf("分组「%s」里还没有股票", group)
					}
					return aisession.Result{Summary: word, Data: map[string]any{"stocks": items}}, nil
				}
				return aisession.Result{
					Summary: fmt.Sprintf("自选股里有 %d 只股票", len(items)),
					Data:    map[string]any{"stocks": items},
				}, nil
			},
		},
		{
			Name:        "list_pools",
			Title:       "查看股票池",
			Description: "列出所有股票池及其筛选条件。在回答「我有哪些池子」之前先查它。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{}}`),
			Permission:  aisession.PermRead,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				pools, err := f.poolList()
				if err != nil {
					return aisession.Result{}, err
				}
				items := make([]map[string]any, 0, len(pools))
				for _, pool := range pools {
					items = append(items, map[string]any{"id": pool.ID, "name": pool.Name, "description": pool.Description, "filters": len(pool.Filters)})
				}
				if len(items) == 0 {
					return aisession.Result{Summary: "还没有自建股票池", Data: map[string]any{"pools": items}}, nil
				}
				names := make([]string, 0, len(pools))
				for _, pool := range pools {
					names = append(names, pool.Name)
				}
				return aisession.Result{
					Summary: fmt.Sprintf("有 %d 个股票池：%s", len(pools), strings.Join(names, "、")),
					Data:    map[string]any{"pools": items},
				}, nil
			},
		},
		{
			Name:        "list_review",
			Title:       "查看复盘记录",
			Description: "查看某个交易日的复盘记录：有哪些股票、加入价是多少、后来涨跌幅如何。在回答「今天复盘怎么样」之前先查它。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"date":{"type":"string","description":"交易日 YYYY-MM-DD，不填则用最近交易日"}}}`),
			Permission:  aisession.PermRead,
			Handler: func(ctx aisession.Context, args map[string]any) (aisession.Result, error) {
				date := strings.TrimSpace(argString(args, "date"))
				view, err := f.ReviewRecord(ctx.Ctx, date)
				if err != nil {
					return aisession.Result{}, err
				}
				items := make([]map[string]any, 0, len(view.Rows))
				for _, row := range view.Rows {
					items = append(items, map[string]any{
						"code": row.Code, "name": row.Name, "added_price": row.AddedPrice,
						"latest_price": row.LatestPrice, "latest_return": row.LatestReturn,
						"today_return": row.TodayReturn,
					})
				}
				if len(items) == 0 {
					return aisession.Result{
						Summary: fmt.Sprintf("%s 的复盘记录还没有股票", view.Date),
						Data:    map[string]any{"date": view.Date, "stocks": items},
					}, nil
				}
				return aisession.Result{
					Summary: fmt.Sprintf("%s 的复盘记录有 %d 只股票", view.Date, len(items)),
					Data:    map[string]any{"date": view.Date, "stocks": items},
				}, nil
			},
		},
	}
	tools = append(tools, f.aiWebTools()...)
	for _, tool := range tools {
		if err := catalog.Register(tool); err != nil {
			log.Printf("注册 AI 助手工具 %s 失败：%v", tool.Name, err)
		}
	}
	return catalog
}

// groupOf is the group a stock shows: the one it has, or the fallback.
func groupOf(group string) string {
	if strings.TrimSpace(group) == "" {
		return "default"
	}
	return group
}

// argString reads a string argument of a tool call.
func argString(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	switch v := args[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return fmt.Sprintf("%v", v)
	case bool:
		if v {
			return "true"
		}
		return "false"
	}
	return ""
}

// argFloat reads a number argument of a tool call.
func argFloat(args map[string]any, key string) (float64, bool) {
	if args == nil {
		return 0, false
	}
	switch v := args[key].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case string:
		var parsed float64
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%g", &parsed); err == nil {
			return parsed, true
		}
	}
	return 0, false
}
