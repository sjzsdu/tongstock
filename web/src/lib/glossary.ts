/**
 * 术语与动作文案的统一来源（WAN-412 / 评审 R-18、R-09）。
 *
 * 界面沿用引擎的英文动作值作为内部数据，但绝不直出给用户：
 * 展示一律走这里的中文文案与 ADR-0001 状态色 class。
 * 六句术语解释是前端静态文案，不改变后端数据口径。
 */

export interface GlossaryEntry {
  term: string;
  /** 一句话解释，首次出现时随术语给出，完整列表在帮助区「术语表」 */
  definition: string;
}

export type GlossaryKey = 'snapshot' | 'frozen' | 'validation' | 'holdout' | 'quota' | 'inferred';

/** 六个术语：快照 / 冻结 / 验证门槛 / 留出验证 / 买入名额 / 推断依据 */
export const GLOSSARY: Record<GlossaryKey, GlossaryEntry> = {
  snapshot: {
    term: '快照',
    definition: '某个交易日收盘后冻结下来的全部真实行情与特征数据，选股和回测都只看同一份快照。',
  },
  frozen: {
    term: '冻结',
    definition: '快照一旦生成就不再回改，保证回测结论和当天看到的决策基于完全相同的数据。',
  },
  validation: {
    term: '验证门槛',
    definition: '方法必须先用历史数据通过证据审查，才有资格进入候选；没达标的方法会被明确拒绝。',
  },
  holdout: {
    term: '留出验证',
    definition: '把时间上更晚的一段行情单独留出来做留出验证检验，避免方法只在历史样本上好看。',
  },
  quota: {
    term: '买入名额',
    definition: '组合同时持有的仓位有限，买入名额占满后即使股票符合条件，也只能降级为观察。',
  },
  inferred: {
    term: '推断依据',
    definition: '该持仓没有原始方法血缘，结论由系统依据现有信息推断，可信度低于有血缘的判断。',
  },
};

export const GLOSSARY_KEYS = Object.keys(GLOSSARY) as GlossaryKey[];

export const GLOSSARY_LIST: GlossaryEntry[] = Object.values(GLOSSARY);

/** 后端动作值 -> 中文文案。界面禁止直出英文动作值。 */
export const ACTION_LABEL: Record<string, string> = {
  buy: '买入候选',
  watch: '观察',
  avoid: '回避',
  insufficient_data: '数据不足',
  exit: '退出',
  reduce: '减仓',
  hold: '继续持有',
};

/** 动作值对应的中文标签，未知值降级为「未知动作」，绝不把英文原样显示。 */
export function actionLabel(action: string | undefined): string {
  return (action && ACTION_LABEL[action]) || '未知动作';
}

/**
 * 持仓动作对应的 ADR-0001 状态色 class（层 3）：
 * 退出用 --status-blocked，减仓用 --status-attention，其余用 --status-neutral。
 */
export function actionStatusClass(action: string | undefined): string {
  if (action === 'exit') return 'status-tag-blocked';
  if (action === 'reduce') return 'status-tag-attention';
  return 'status-tag-neutral';
}

/** 是否为需要处理的动作（退出/减仓） */
export function isUrgentAction(action: string | undefined): boolean {
  return action === 'exit' || action === 'reduce';
}
