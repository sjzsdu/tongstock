package universe

import "context"

// Resolver 把一个池解析成某交易日的成分股。
//
// 这是「方法 ↔ 股票池」真正生效的那一环：验证侧用它决定回测跑在哪些股票
// 上，选股侧用它决定方法只在哪些股票里选。
//
// pitSafe 说明这次解析是不是为了历史回测：
//   - true（回测）：只用时点安全的条件（板块、交易所、ST、停牌、退市、
//     上市天数）。市值、价格、换手率这类只有当天的值的条件不能用进历史
//     回测——那是未来函数。
//   - false（选股当天）：应用完整条件。
type Resolver interface {
	// Resolve 返回池在 date 那天的成分股代码（升序、去重）。
	// 池 ID 未知时返回错误：调用方据此按「不限制」处理，而不是假装池是空的。
	Resolve(ctx context.Context, poolID, date string, pitSafe bool) ([]string, error)
}
