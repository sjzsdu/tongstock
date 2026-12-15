import type { PositionDecision } from '../api/client'

/**
 * 持仓风险处置动作的产品文案。
 *
 * 后端返回的是 exit / reduce / hold 等英文枚举，首页持仓列表与持仓页风险队列
 * 共用同一份映射，避免中文化只改一处、另一处仍露出英文。
 */
export const POSITION_ACTION_LABEL: Record<PositionDecision['action'], string> = {
  exit: '退出',
  reduce: '减仓',
  hold: '继续持有',
  watch: '观察',
  insufficient_data: '数据不足',
}
