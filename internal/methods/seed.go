package methods

// SeedCandidate 是一个内置示例方法定义，附带它在产品里的用途说明。
// 它只是「编译器输入」，是否可信由验证工厂在真实冻结数据上回测决定，
// 本包不声明任何有效性。
type SeedCandidate struct {
	Key       string
	Rationale string
	Candidate *Candidate
	// Family 是这个方法注册时使用的 family_id；空 = 由 key 推导。
	//
	// 重跑验证时它让重验落回方法原来的 family：同一个方法追加一个新版本，
	// 而不是新建一个同名方法。
	Family string
}

// 内置种子全部使用默认池 universe_usable：错杀在各个板块都发生，限定板块
// 反而会把样本削没。池不是装饰：方法在自己的池上回测，选股时也只在那个池里选。

// SeedCandidates 返回内置示例方法（冷启动种子）。
//
// 只保留通过样本外验证的方法。此前的 14 个趋势/动量/超卖类种子在组合账户
// 口径下都没跑过等权基准（组合夏普 -0.77~0.42，门槛 0.50），已从内置库移除；
// 需要时可在 git 历史里找回定义。
//
// 设计约束（与选股链路一致，避免「验证通过但选股永不触发」的假象）：
//   - 全部使用单日可判定的状态条件，不含 cross / in_window（选股只持有
//     单日冻结特征快照，无法回看历史）。
//   - 显式声明 FeatureDeps，使选股阶段能对缺失特征 fail closed。
//   - 仓位 10% 等权，满足 critic 的单票权重硬上限。
func SeedCandidates() []SeedCandidate {
	return []SeedCandidate{
		{Key: "bias20_deep_reversal", Rationale: "极端超跌反转：20 日乖离率低于 -18% 的恐慌盘，且当日收在振幅上 70% 以上，只做最极端的错杀反弹。", Candidate: seedBias20DeepReversal()},
	}
}

func indicator(name string) map[string]any {
	return map[string]any{"type": "indicator", "indicator": name}
}

func seedBias20DeepReversal() *Candidate {
	pct := 0.10
	stopLoss := -0.08
	takeProfit := 0.15
	return &Candidate{
		Name:           "极端超跌反转",
		Description:    "20 日乖离率低于 -18%（恐慌性错杀）且当日收在振幅上 70% 以上时博弈反弹；乖离率修复到 -8% 离场。",
		SourceKind:     "structured",
		Universe:       "universe_usable",
		FeatureDeps:    []string{"bias20", "closepos"},
		PositionMode:   "pct_equity",
		PositionPct:    &pct,
		HoldingMaxDays: 15,
		HoldingMinDays: 2,
		StopLossPct:    &stopLoss,
		TakeProfitPct:  &takeProfit,
		Entry: map[string]any{
			"type": "and",
			"children": []any{
				compare("lt", indicator("bias20"), constant(-0.18)),
				compare("gt", indicator("closepos"), constant(0.7)),
			},
		},
		Exit: compare("gt", indicator("bias20"), constant(-0.08)),
	}
}

func constant(value float64) map[string]any {
	return map[string]any{"type": "constant", "value": value}
}

func compare(op string, left, right map[string]any) map[string]any {
	return map[string]any{"type": "compare", "op": op, "left": left, "right": right}
}
