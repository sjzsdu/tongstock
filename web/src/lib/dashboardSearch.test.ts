import { describe, expect, it } from 'vitest';
import { resolveSearchAction, SEARCH_HINT } from './dashboardSearch';

describe('resolveSearchAction', () => {
  it('6 位纯数字（含首尾空格）按回车打开个股', () => {
    expect(resolveSearchAction('600000')).toEqual({ kind: 'stock', code: '600000' });
    expect(resolveSearchAction('  000001  ')).toEqual({ kind: 'stock', code: '000001' });
  });

  it('非代码文本按回车走 AI 研究', () => {
    expect(resolveSearchAction('连续放量的方法')).toEqual({ kind: 'ai', text: '连续放量的方法' });
    expect(resolveSearchAction('分析 600000 的买点')).toEqual({ kind: 'ai', text: '分析 600000 的买点' });
  });

  it('7 位数字不是个股代码', () => {
    expect(resolveSearchAction('6000001').kind).toBe('ai');
  });

  it('空输入不触发动作', () => {
    expect(resolveSearchAction('')).toEqual({ kind: 'empty' });
    expect(resolveSearchAction('   ')).toEqual({ kind: 'empty' });
  });

  it('代码与文本的提示不同，且与回车动作共用一个 kind', () => {
    expect(resolveSearchAction('600000').kind).toBe('stock');
    expect(resolveSearchAction('怎么选股').kind).toBe('ai');
    expect(SEARCH_HINT.stock).not.toBe(SEARCH_HINT.ai);
    expect(SEARCH_HINT.stock).toContain('打开个股');
    expect(SEARCH_HINT.ai).toContain('AI 研究');
  });
});
