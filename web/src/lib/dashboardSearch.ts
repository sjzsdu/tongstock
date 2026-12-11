/**
 * Hero 搜索框的单一行为判定。
 *
 * 提示文案与回车后的动作都由这里决定，避免「提示写打开个股、回车却跑 AI」这种
 * 行为和预期不一致的问题。6 位纯数字的 trim 结果走个股详情，其余非空文本走
 * AI 研究，空输入不触发任何动作。
 */
export type SearchAction =
  | { kind: 'stock'; code: string }
  | { kind: 'ai'; text: string }
  | { kind: 'empty' };

const STOCK_CODE = /^\d{6}$/;

export function resolveSearchAction(query: string): SearchAction {
  const text = query.trim();
  if (!text) return { kind: 'empty' };
  if (STOCK_CODE.test(text)) return { kind: 'stock', code: text };
  return { kind: 'ai', text };
}

/** 搜索框下方的即时提示，键与 resolveSearchAction 的 kind 一一对应。 */
export const SEARCH_HINT: Record<SearchAction['kind'], string> = {
  stock: '按 Enter 打开个股',
  ai: '按 Enter 开始 AI 研究',
  empty: '输入股票代码、方法名称，或自然语言问题',
};
