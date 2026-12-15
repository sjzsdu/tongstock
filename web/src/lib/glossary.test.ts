import { describe, expect, it } from 'vitest';
import {
  ACTION_LABEL,
  GLOSSARY,
  GLOSSARY_LIST,
  actionLabel,
  actionStatusClass,
  isUrgentAction,
} from './glossary';

describe('术语词典', () => {
  it('恰好提供六个术语，每个都有一句话解释', () => {
    expect(GLOSSARY_LIST).toHaveLength(6);
    for (const entry of GLOSSARY_LIST) {
      expect(entry.definition.length).toBeGreaterThan(8);
    }
    expect(Object.keys(GLOSSARY)).toEqual([
      'snapshot',
      'frozen',
      'validation',
      'holdout',
      'quota',
      'inferred',
    ]);
  });
});

describe('动作中文化与状态色', () => {
  it('后端动作值一律映射为中文，不直出英文', () => {
    expect(actionLabel('exit')).toBe('退出');
    expect(actionLabel('reduce')).toBe('减仓');
    expect(actionLabel('hold')).toBe('继续持有');
    expect(actionLabel('watch')).toBe('观察');
    expect(actionLabel('insufficient_data')).toBe('数据不足');
    expect(actionLabel(undefined)).toBe('未知动作');
    for (const english of ['exit', 'reduce', 'hold', 'watch']) {
      expect(Object.values(ACTION_LABEL)).not.toContain(english);
    }
  });

  it('动作颜色符合 ADR-0001：退出红、减仓橙、其余中性灰', () => {
    expect(actionStatusClass('exit')).toBe('status-tag-blocked');
    expect(actionStatusClass('reduce')).toBe('status-tag-attention');
    expect(actionStatusClass('hold')).toBe('status-tag-neutral');
  });

  it('需处理仅指退出与减仓', () => {
    expect(isUrgentAction('exit')).toBe(true);
    expect(isUrgentAction('reduce')).toBe(true);
    expect(isUrgentAction('hold')).toBe(false);
    expect(isUrgentAction('watch')).toBe(false);
  });
});
