import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { SellConfirmContent } from './Portfolio';
import type { TradeInfo } from '../api/client';
import type { QuoteItem } from '../types/api';

const position: TradeInfo = {
  id: 1,
  code: '600519',
  name: '贵州茅台',
  action: 'buy',
  price: 1500,
  quantity: 100,
  quantity_known: true,
  average_cost: 1500,
  signal: 'test',
  ktype: 'day',
  reason: 'test',
  created_at: '2026-12-01T00:00:00Z',
};

const quote: QuoteItem = {
  Code: '600519',
  Name: '贵州茅台',
  Price: 1600,
  Open: 0,
  High: 0,
  Low: 0,
  LastClose: 0,
  Volume: 0,
  Amount: 0,
  SVol: 0,
  BVol: 0,
};

/**
 * 卖出二次确认弹窗必须把名称、代码、价格、数量、预计金额和不可撤销提示
 * 摆在用户眼前，让误触在提交前就被拦下（评审 R-01）。
 */
describe('SellConfirmContent', () => {
  it('数量未知时明确标注「数量未知」，预计金额不伪造', () => {
    const html = renderToStaticMarkup(
      <SellConfirmContent position={position} quote={quote} />
    );

    expect(html).toContain('贵州茅台');
    expect(html).toContain('600519');
    expect(html).toContain('1600.00');
    expect(html).toContain('数量未知');
    expect(html).not.toContain('1,600,000.00');
  });

  it('数量可用时展示股数与按现价计算的预计金额', () => {
    const html = renderToStaticMarkup(
      <SellConfirmContent position={position} quote={quote} quantity={100} />
    );

    expect(html).toContain('100 股');
    expect(html).toContain('160,000.00');
    expect(html).toContain('不可撤销');
  });
});
