// Package methodseed 是「内置示例方法」应用服务：把编译、真实数据回测验证、
// 方法库注册串成一条可复现的链路，让冷启动时方法库立刻有经过真实回测的方法，
// 而不是一个永远为 0 的榜单。
//
// 它不产生任何虚假事实：每个方法是否可信完全由验证工厂在冻结真实数据上的
// 回测结果决定；未过门槛的方法会被如实标注为未通过，绝不硬编码为 verified。
package methodseed

import (
	"time"

	"github.com/sjzsdu/tongstock/internal/methods"
)

// Options 控制一次内置示例方法载入。
type Options struct {
	// SnapshotID 复用已冻结的真实数据快照；空 = 新建一个专用快照。
	SnapshotID string
	// Universe 验证用的真实代码列表；空 = 由 UniverseSource 解析。
	Universe []string
	// DateStart / DateEnd 验证区间；空 = 由 UniverseSource 的默认区间。
	DateStart string
	DateEnd   string
	// MaxCodes 解析股票池时的上限（<=0 表示不设上限，使用全部合格股票）。
	MaxCodes int
	// Keys 只载入指定 key 的种子方法；空 = 全部。
	Keys []string
	// Candidates 额外的自定义候选方法（与内置种子一起走同一验证管线）。
	// 用于把分层研究结论固化为方法变体做对照验证。
	Candidates []*methods.Candidate
	// CandidateFamily 是 Candidates 里那个方法注册时使用的 family_id；
	// 空 = 由候选的 key 推导（"seed-custom-" + 名称 slug）。重跑一个已存在
	// 的方法时传入它原来的 family_id，注册就会在同一个方法上追加版本，
	// 而不是新建一个方法。
	CandidateFamily string
	// OnlyCandidates 只验证 Candidates，不载入内置种子方法。
	//
	// 桌面端的「重跑验证」用它：一个方法的重新验证只该动那个方法，
	// 不该顺手把 15 个内置种子再跑一遍（那要 15 次全池回测）。
	// CLI 的「载入种子 + 附加候选」不用它：那里两种都要。
	OnlyCandidates bool
	// ForceRevalidate 让这次载入忽略「同内容方法已登记过且证据仍可用」的
	// 幂等闸门。
	//
	// 「重跑验证」必须重跑：证据要按当前数据重算，方法要在原方法上追加
	// 一个版本。只有「载入内置示例方法」这种可重复的动作才让闸门生效，
	// 否则一个已经验证通过的方法将永远无法用新数据重验。
	ForceRevalidate bool
	// Revalidations 是「重跑已有方法」的清单：每个方法带着它自己的
	// family_id，重验在同一个方法上追加版本，而不是新建一个方法。
	//
	// 它与 Candidates 的区别是 family 逐个指定：批量重验时不同方法的
	// family 不一样，用一个 CandidateFamily 覆盖不了。
	Revalidations []Revalidation
	// SplitType 回测切分类型: fixed / walk_forward（空 = 默认 walk_forward）。
	SplitType string
	// DiscoveryTrials 发现阶段搜索尝试次数（用于多重检验惩罚，0 = 不惩罚）。
	DiscoveryTrials int
}

// Revalidation 是「重跑一个已有方法」的请求：它原来的 family_id 和
// 从它最新编译产物还原出来的候选方法。
type Revalidation struct {
	FamilyID  string
	Candidate *methods.Candidate
}

// Outcome 是单个内置方法载入后的真实结果。
type Outcome struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	MethodID       string   `json:"method_id,omitempty"`
	MethodHash     string   `json:"method_hash,omitempty"`
	Status         string   `json:"status"`
	Confidence     string   `json:"confidence,omitempty"`
	Passable       bool     `json:"passable"`
	OOSTrades      int      `json:"oos_trades"`
	OOSReturn      float64  `json:"oos_return"`
	OOSMaxDrawdown float64  `json:"oos_max_drawdown"`
	ResultHash     string   `json:"result_hash,omitempty"`
	Blockers       []string `json:"blockers,omitempty"`
	Error          string   `json:"error,omitempty"`
	// Universe 是这个方法验证时用的股票池 ID；UniverseSize 是那个池里实际
	// 参与验证的股票数。Note 写这次验证的口径说明（池不在目录里、验证跑在
	// 默认池上、池里有股票日线不足），页面上要如实显示。
	Universe     string `json:"universe,omitempty"`
	UniverseSize int    `json:"universe_size,omitempty"`
	Note         string `json:"note,omitempty"`
}

// Result 是一次内置示例方法载入的整体结果。
type Result struct {
	SnapshotID   string    `json:"snapshot_id"`
	UniverseSize int       `json:"universe_size"`
	DateStart    string    `json:"date_start"`
	DateEnd      string    `json:"date_end"`
	Outcomes     []Outcome `json:"outcomes"`
	Registered   int       `json:"registered"`
	Verified     int       `json:"verified"`
	FinishedAt   time.Time `json:"finished_at"`
}
