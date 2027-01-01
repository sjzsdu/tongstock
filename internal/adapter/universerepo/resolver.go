// Package universerepo 把「方法声明的股票池」解析成某交易日的真实成分股。
//
// 它是「方法 ↔ 股票池」真正生效的那一环：验证侧让方法在自己的池上回测，
// 选股侧也只在那个池里选，而不是所有方法都摊在整个市场上。
//
// 口径分两类：
//   - 内置池（universe_usable / universe_main / universe_gem / ...）：条件写在
//     领域层的池目录里，直接交给快照宇宙构建器按交易日重建——ST、停牌、退市、
//     上市天数这些条件都是时点安全的，历史回测与当天选股用的是同一套口径。
//   - 用户自建池（pool:<股票池ID>）：条件存在应用自己的股票池库里，先按条件
//     筛出候选代码，再叠加可交易性过滤（停牌、退市、上市不满 60 天）。
package universerepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"

	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/stockpoolrepo"
	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/universe"
	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// pitSafeFields 是历史回测里允许参与的自建池条件字段。
//
// 回测的每一根 bar 都在过去，只有「不随时间改变」或「随状态历史重建」的属性
// 才能安全地用于历史：
//   - exchange：交易所由代码决定，一辈子不变；
//   - board：板块同样由代码前缀决定；
//   - excludeST：ST 是证券状态而不是行情数值，随状态历史变化。
//
// 市值、价格、换手率、涨跌幅、量比只有当天的值：拿它们去筛历史日期，等于用
// 今天看到的行情决定昨天买什么，得到的是未来函数而不是回测结果。
// 未知字段一律跳过——宁可少一个条件，也不能让未来数据混进回测。
var pitSafeFields = []string{"exchange", "board", "excludeST"}

// Resolver 按池 ID 解析某个交易日的成分股。
type Resolver struct {
	provider   *marketsnapshotrepo.SQLiteUniverseProvider
	pools      *stockpool.Store
	infos      *stockinfo.Store
	storage    *storage.Storage
	blockCodes func(file, name string) ([]string, error)
}

// SetBlockCodes sets the function used to resolve a block's member codes.
// It is optional: without it, a pool's block selection is ignored.
func (r *Resolver) SetBlockCodes(fn func(file, name string) ([]string, error)) {
	r.blockCodes = fn
}

// New 创建股票池解析器。
func New(store *storage.Storage) (*Resolver, error) {
	pools, err := stockpool.New(store)
	if err != nil {
		return nil, fmt.Errorf("打开股票池存储失败: %w", err)
	}
	infos, err := stockinfo.New(store)
	if err != nil {
		return nil, fmt.Errorf("打开股票信息存储失败: %w", err)
	}
	return &Resolver{
		provider: marketsnapshotrepo.NewSQLiteUniverseProvider(store),
		pools:    pools,
		infos:    infos,
		storage:  store,
	}, nil
}

// Resolve 返回池在 date 那天的成分股代码（升序、去重）。
//
// pitSafe=true 表示这次解析是为了历史回测：只有时点安全的条件参与筛选。
// 池 ID 未知时返回错误，调用方据此按「不限制」处理，而不是假装池是空的。
func (r *Resolver) Resolve(ctx context.Context, poolID, date string, pitSafe bool) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pool, ok := universe.ByID(poolID)
	if !ok {
		return nil, fmt.Errorf("未知股票池 %s", poolID)
	}
	if pool.IsCustom() {
		return r.resolveCustom(pool.CustomPoolID, date, pitSafe)
	}
	return r.resolveBuiltin(pool, date)
}

// resolveBuiltin 解析内置池：条件全部来自池目录，交给快照宇宙构建器按交易日
// 重建（板块过滤与 ST/停牌/退市/上市天数都在那里一次做完）。
func (r *Resolver) resolveBuiltin(pool universe.Pool, date string) ([]string, error) {
	def := marketsnapshot.UniverseDefinition{
		Name:             pool.ID,
		ExcludeST:        pool.ExcludeST,
		ExcludeSuspended: pool.ExcludeSuspended,
		ExcludeDelisted:  pool.ExcludeDelisted,
		MinIpoDays:       pool.MinIpoDays,
		Board:            pool.Board,
	}
	members, err := r.provider.BuildUniverse(date, def)
	if err != nil {
		return nil, fmt.Errorf("构建股票池 %s 失败: %w", pool.ID, err)
	}
	return selectedCodes(members), nil
}

// resolveCustom 解析用户自建池：先按池里的条件筛出候选代码，再叠加可交易过滤。
func (r *Resolver) resolveCustom(customID, date string, pitSafe bool) ([]string, error) {
	pool, err := r.pools.GetByID(customID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("未找到股票池 %s", customID)
		}
		return nil, fmt.Errorf("读取股票池 %s 失败: %w", customID, err)
	}
	infos, err := r.infos.GetAll()
	if err != nil {
		return nil, fmt.Errorf("读取股票信息失败: %w", err)
	}
	if pool.BlockFile != "" && pool.BlockName != "" && r.blockCodes != nil {
		codes, err := r.blockCodes(pool.BlockFile, pool.BlockName)
		if err == nil {
			allowed := make(map[string]bool, len(codes))
			for _, c := range codes {
				allowed[c] = true
			}
			filtered := infos[:0]
			for _, info := range infos {
				if allowed[info.Code] {
					filtered = append(filtered, info)
				}
			}
			infos = filtered
		}
	}
	filters := pool.Filters
	if pitSafe {
		filters = pitSafeFilters(filters)
	}
	// 条件求值复用股票池仓库的同一套语义（与桌面端池视图一致），
	// 这里不另造一套字段解释，免得同一个池在两处算出不同结果。
	stockpoolrepo.ApplyPricePositions(r.storage, infos, stockpoolrepo.PricePositionDaysFromFilters(filters)...)
	matched := stockpoolrepo.FilterInfos(infos, filters)
	required := make([]string, 0, len(matched))
	for _, info := range matched {
		required = append(required, info.Code)
	}
	if len(required) == 0 {
		// 条件没命中任何股票，池就是空的。这里必须提前返回：空的
		// RequiredCodes 在宇宙构建器里表示「不限制」，会让全市场都算命中。
		return []string{}, nil
	}
	// 叠加可交易过滤：当日停牌、已退市、上市不满 universe.MinIpoDays 天的股票
	// 都不能进池。ST 不在这里额外排除——用户池要不要排除 ST 由 excludeST
	// 条件自己决定，解析器不替用户改口径。
	def := marketsnapshot.UniverseDefinition{
		Name:             pool.ID,
		RequiredCodes:    required,
		ExcludeSuspended: true,
		ExcludeDelisted:  true,
		MinIpoDays:       universe.MinIpoDays,
	}
	members, err := r.provider.BuildUniverse(date, def)
	if err != nil {
		return nil, fmt.Errorf("构建股票池 %s 失败: %w", pool.ID, err)
	}
	return selectedCodes(members), nil
}

// selectedCodes 取宇宙里被选中的成员代码（升序、去重）。
func selectedCodes(members []marketsnapshot.UniverseMember) []string {
	seen := make(map[string]bool, len(members))
	out := make([]string, 0, len(members))
	for _, m := range members {
		if !m.Selected || seen[m.Code] {
			continue
		}
		seen[m.Code] = true
		out = append(out, m.Code)
	}
	sort.Strings(out)
	return out
}

// pitSafeFilters 只保留时点安全的条件（历史回测用）。
func pitSafeFilters(filters []stockpool.StockPoolFilter) []stockpool.StockPoolFilter {
	out := make([]stockpool.StockPoolFilter, 0, len(filters))
	for _, f := range filters {
		if isPitSafeField(f.Field) {
			out = append(out, f)
		}
	}
	return out
}

// isPitSafeField 判断这个条件字段能否用于历史回测。
func isPitSafeField(field string) bool {
	for _, safe := range pitSafeFields {
		if field == safe {
			return true
		}
	}
	return false
}

var _ universe.Resolver = (*Resolver)(nil)
