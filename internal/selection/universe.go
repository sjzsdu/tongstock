package selection

// 方法与股票池的绑定：方法声明了哪个池，它就在哪个池里被选。
//
// 口径（诚实优先）：
//   - 方法没有声明池 → 不限制：整个快照宇宙都参与，与从前一致。
//   - 方法声明的池不在目录里（老的、只带标签的方法）→ 同样不限制：它们
//     继续可用，不能因为一个看不懂的标签就选不出票。
//   - 池在目录里 → 解析它的成分股，与今天的快照取交集。交集为空说明这个
//     方法今天在这个池里一只股票都没有，调用方如实排除它。

import (
	"context"
	"fmt"
	"strings"

	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/universe"
)

// resolveMethodPool 解析方法声明的股票池，返回它在今天能选的股票集合。
//
// 第二个返回值是「池是否被解析」：false 表示不限制。
func (e *Engine) resolveMethodPool(ctx context.Context, m *methodregistry.Method, date string, snapshotCodes []string) (string, map[string]bool, bool, error) {
	if e.pools == nil || m == nil {
		return "", nil, false, nil
	}
	v := currentVersion(m)
	if v == nil || v.Method == nil {
		return "", nil, false, nil
	}
	poolID := strings.TrimSpace(v.Method.Scope.Universe)
	if poolID == "" || !universe.IsKnown(poolID) {
		return poolID, nil, false, nil
	}
	codes, err := e.pools.Resolve(ctx, poolID, date, false)
	if err != nil {
		return poolID, nil, false, fmt.Errorf("解析股票池 %s 失败: %w", poolID, err)
	}
	inSnapshot := make(map[string]bool, len(snapshotCodes))
	for _, code := range snapshotCodes {
		inSnapshot[code] = true
	}
	members := make(map[string]bool, len(codes))
	for _, code := range codes {
		if inSnapshot[code] {
			members[code] = true
		}
	}
	return poolID, members, true, nil
}
