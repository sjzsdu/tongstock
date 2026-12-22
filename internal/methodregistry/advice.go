package methodregistry

import "strings"

// maxAdvice 是建议条数上限：一次最多给 3 条，避免把方法卡刷成说明书。
const maxAdvice = 3

// GateAdvice 针对未通过的门槛给出 1~3 条可执行建议。
//
// 只对「实际值已知且确实没过」的门槛提建议：实际值未知时问题定位不了，
// 任何建议都是猜测，宁可不说。验证标准本身不可调，所以建议只能落在方法侧
// （持有期、股票池、仓位、信号条件、验证切分），绝不放宽验证标准。
// 全部通过时返回空切片。
func GateAdvice(gates []GateResult) []string {
	advice := make([]string, 0, maxAdvice)
	for _, g := range gates {
		if len(advice) >= maxAdvice {
			break
		}
		if !g.Known || g.Passed {
			continue
		}
		advice = append(advice, adviceFor(g))
	}
	return advice
}

// adviceFor 按门槛名给出具体做法；拿不到专属模板时退回到通用的调整方向。
func adviceFor(g GateResult) string {
	if fn, ok := gateAdviceTemplates[g.Name]; ok {
		return fn(g.Actual)
	}
	return "可调整持有期、选股条件或仓位结构后重新验证一次。"
}

// withActual 把实际值插进建议句首。实际值缺失、未知或太长（内核的描述文本）
// 时不插入，避免建议退化成对证据的复读。
func withActual(prefix, actual, suffix string) string {
	v := strings.TrimSpace(actual)
	if v == "" || v == unknownActual || len([]rune(v)) > 12 {
		return prefix + suffix
	}
	return prefix + " " + v + " " + suffix
}

// gateAdviceTemplates 是每个门槛对应的可执行做法。
// 措辞里不出现「门槛」「阈值」：验证标准是给定的红线，只能在方法侧找解法。
var gateAdviceTemplates = map[string]func(actual string) string{
	"样本外交易": func(a string) string {
		return withActual("样本外交易", a, "未达 8 笔：可把持有期放宽到 20 日以上，或换更宽的股票池再验证一次，减少信号过稀导致的交易不足。")
	},
	"硬门槛交易": func(a string) string {
		return withActual("硬门槛交易", a, "未达 10 笔：可放宽入场条件或延长持有期，让同一段行情里产生更多完整交易。")
	},
	"样本量": func(a string) string {
		return withActual("样本量", a, "未达 30：可扩大验证区间或股票池，把可统计的样本量堆到 30 以上再判断。")
	},
	"样本外夏普": func(a string) string {
		return withActual("样本外夏普", a, "未达 0.50：可尝试放宽持有期到 20 日以上，或换更宽的股票池再验证一次。")
	},
	"样本外最大回撤": func(a string) string {
		return withActual("样本外最大回撤", a, "超过 40%：可把单票上限压到 10% 以内并加上止损规则，先把回撤压下来再验证。")
	},
	"成本占比": func(a string) string {
		return withActual("成本占比", a, "超过 30%：可把持有期延长到 20 日以上压低换手，减少手续费与冲击成本。")
	},
	"单票权重": func(a string) string {
		return withActual("单票权重", a, "超过 15%：可把单票上限压到 10% 并配合分散选股，别把仓位压在少数标的上。")
	},
	"集中度": func(a string) string {
		return withActual("集中度", a, "超过 50%：可扩大选股池或改成等权分散持仓，降低对少数标的的依赖。")
	},
	"超额收益": func(a string) string {
		return withActual("超额收益", a, "低于 2%：可加入择时过滤（例如只在大盘均线之上开仓），争取跑赢基准。")
	},
	"超额夏普": func(a string) string {
		return withActual("超额夏普", a, "低于 0.20：可加入择时过滤或降低单票集中度，提升风险调整后的相对表现。")
	},
	"隔离期": func(a string) string {
		return withActual("隔离期", a, "不足 5 天：把验证切分的 embargo 设成 5 天以上再跑一次，防前视偏差，这项隔离要求不能往下调。")
	},
	"清洗期": func(a string) string {
		return withActual("清洗期", a, "不足 3 天：把验证切分的 purge 设成 3 天以上再跑一次，防训练集信息泄漏，这项清洗要求不能往下调。")
	},
	"训练集占比 / 特征重叠": func(a string) string {
		return withActual("训练集占比", a, "低于 50%：可扩大训练区间并留出独立的样本外区间，再验证一次。")
	},
}
