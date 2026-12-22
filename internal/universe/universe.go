// Package universe 是「方法适用于哪些股票」的领域模型：股票池目录、池的
// 中文名，以及方法怎么声明自己适用哪个池。
//
// 一个池就是一组可机器判定的条件：板块（主板/创业板/科创板/北交所）与
// 可交易性（排除 ST、停牌、退市、上市不满 N 天）。用户自建的池用
// "pool:<股票池ID>" 引用，它的条件存在应用自己的股票池库里。
//
// 池 ID 是方法契约的一部分：方法声明了哪个池，它的验证就在那个池上回测，
// 选股也只在那个池里选。目录里没有的 ID 不作限制（老的、只带标签的方法
// 继续可用），但页面必须把它标成「未知池」，不能当作默认池。
package universe

import "strings"

const (
	// DefaultPoolID 是默认池：除 ST、停牌、退市、上市不满 60 天的 A 股。
	DefaultPoolID = "universe_usable"
	// CustomPrefix 是用户自建池的 ID 前缀。
	CustomPrefix = "pool:"
	// MinIpoDays 是可交易过滤里的上市天数门槛：上市不满这个天数的股票
	// 不进池（次新股没有足够的可交易历史）。
	MinIpoDays = 60
)

// 板块：代码前缀推导，与快照宇宙构建用的是同一套口径。
const (
	BoardMain    = "main"
	BoardGEM     = "gem"
	BoardSTAR    = "star"
	BoardBeijing = "beijing"
)

// Pool 是一个股票池：可机器判定的条件 + 给用户看的中文名。
type Pool struct {
	// ID 是池的标识，也是方法 Scope.Universe 里存的值。
	ID string
	// Name 是给用户看的中文名；用户自建池的名字由它的股票池记录给出，
	// 这里留空。
	Name string
	// Description 是一句话说明它装的是什么。
	Description string
	// Board 限制板块；空 = 不限。
	Board string
	// ExcludeST / ExcludeSuspended / ExcludeDelisted / MinIpoDays 是
	// 可交易性过滤：这几条都是时点安全的（按交易日的状态重建）。
	ExcludeST        bool
	ExcludeSuspended bool
	ExcludeDelisted  bool
	MinIpoDays       int
	// CustomPoolID 非空 = 用户自建池，条件存在应用自己的股票池库里。
	CustomPoolID string
}

// IsCustom 是这个池是不是用户自建的。
func (p Pool) IsCustom() bool { return p.CustomPoolID != "" }

// builtin 是内置池目录。顺序即页面上的顺序：默认池排第一。
var builtin = []Pool{
	{
		ID: "universe_usable", Name: "全市场可交易",
		Description: "除 ST、停牌、退市、上市不满 60 天的 A 股",
		ExcludeST:   true, ExcludeSuspended: true, ExcludeDelisted: true, MinIpoDays: MinIpoDays,
	},
	{
		ID: "universe_main", Name: "沪深主板",
		Description: "沪深主板（60/00 开头），叠加可交易过滤",
		Board:       BoardMain,
		ExcludeST:   true, ExcludeSuspended: true, ExcludeDelisted: true, MinIpoDays: MinIpoDays,
	},
	{
		ID: "universe_gem", Name: "创业板",
		Description: "创业板（300/301 开头），叠加可交易过滤",
		Board:       BoardGEM,
		ExcludeST:   true, ExcludeSuspended: true, ExcludeDelisted: true, MinIpoDays: MinIpoDays,
	},
	{
		ID: "universe_star", Name: "科创板",
		Description: "科创板（688 开头），叠加可交易过滤",
		Board:       BoardSTAR,
		ExcludeST:   true, ExcludeSuspended: true, ExcludeDelisted: true, MinIpoDays: MinIpoDays,
	},
	{
		ID: "universe_beijing", Name: "北交所",
		Description: "北交所（8/4 开头），叠加可交易过滤",
		Board:       BoardBeijing,
		ExcludeST:   true, ExcludeSuspended: true, ExcludeDelisted: true, MinIpoDays: MinIpoDays,
	},
}

// Catalog 是内置池目录的副本。
func Catalog() []Pool {
	return append([]Pool(nil), builtin...)
}

// Default 是默认池：不指定股票池时用它。
func Default() Pool { return builtin[0] }

// ByID 按 ID 取池。第二个返回值说明这个 ID 是否是已知的池：
// 内置池与 "pool:<股票池ID>" 形式的引用都是已知的；其它 ID 未知。
func ByID(id string) (Pool, bool) {
	id = strings.TrimSpace(id)
	for _, p := range builtin {
		if p.ID == id {
			return p, true
		}
	}
	if custom, ok := CustomPoolID(id); ok {
		return Pool{ID: id, CustomPoolID: custom}, true
	}
	return Pool{}, false
}

// IsKnown 是这个池 ID 是否在目录里。
func IsKnown(id string) bool {
	_, ok := ByID(id)
	return ok
}

// CustomPoolID 取出用户自建池的 ID；不是自建池时第二个返回值是 false。
func CustomPoolID(id string) (string, bool) {
	id = strings.TrimSpace(id)
	rest, ok := strings.CutPrefix(id, CustomPrefix)
	if !ok {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	return rest, true
}

// Label 是池的中文名。未知池返回它自己的 ID：页面据此显示「未知池」，
// 而不是编一个名字。
func Label(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return Default().Name
	}
	if pool, ok := ByID(id); ok && pool.Name != "" {
		return pool.Name
	}
	return id
}

// BoardOf 按代码前缀推导板块。代码前缀是时点安全的：一只股票的板块
// 不会随时间改变，所以它可以用于历史回测的股票池。
func BoardOf(code string) string {
	switch {
	case strings.HasPrefix(code, "300"), strings.HasPrefix(code, "301"):
		return BoardGEM
	case strings.HasPrefix(code, "688"):
		return BoardSTAR
	case strings.HasPrefix(code, "8"), strings.HasPrefix(code, "4"):
		return BoardBeijing
	default:
		return BoardMain
	}
}
