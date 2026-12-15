import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

/**
 * 路由级 h1 回归护栏：每个路由页必须在所有状态分支里都渲染 h1。
 * 静态统计每个文件的 level={1} 出现次数，防止后续改动（如 WAN-413 动 Portfolio.tsx）
 * 只保留正常态 h1 而漏掉 loading / 空 / 错误态。
 */
const srcDir = fileURLToPath(new URL('../', import.meta.url));
const read = (rel: string) => readFileSync(`${srcDir}${rel}`, 'utf8');

const pages: Array<[string, number]> = [
  ['pages/Dashboard.tsx', 1],
  ['pages/Portfolio.tsx', 1],
  ['pages/Monitoring.tsx', 3], // loading / 暂无数据 / 报告
  ['pages/SelectionResult.tsx', 3], // loading / 未找到 / 正常
  ['pages/news/EventDetail.tsx', 3], // loading / 未找到 / 正常
  ['pages/index/IndexDetail.tsx', 1], // 常驻 h1，覆盖 ready 之外的状态
  ['pages/stock/StockDetail.tsx', 1], // 常驻 h1，覆盖加载/无行情状态
  ['pages/Observations.tsx', 1],
  ['pages/Watchlist.tsx', 1],
  ['pages/Blocks.tsx', 1],
  ['pages/Screen.tsx', 1],
  ['pages/settings/SettingsPage.tsx', 1],
  ['pages/AgentWeb.tsx', 1],
  ['pages/Paradigms.tsx', 1],
  ['pages/MyMethods.tsx', 1],
  ['pages/Methods.tsx', 1],
  ['pages/StateCompare.tsx', 1],
  ['pages/news/NewsHome.tsx', 1],
  ['pages/NotFound.tsx', 1],
  ['pages/stock/StockChoose.tsx', 1],
];

describe('路由页 h1 覆盖', () => {
  it.each(pages)('%s 至少保留预期数量的 h1 渲染点', (file, min) => {
    const text = read(file);
    const count = (text.match(/level=\{1\}/g) || []).length + (text.match(/<h1[ >]/g) || []).length;
    expect(count, `${file} 的 h1 渲染点不足`).toBeGreaterThanOrEqual(min);
  });

  it('TdxContent 不再直接输出 h3（避免 h1→h3 跳级）', () => {
    expect(read('components/TdxContent.tsx')).not.toMatch(/<h3[ >]/);
  });
});
