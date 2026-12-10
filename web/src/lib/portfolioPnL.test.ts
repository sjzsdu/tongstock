import { describe, expect, it } from 'vitest';
import { positionMetrics, portfolioSummary } from './portfolioPnL';
import type { TradeInfo } from '../api/client';
import type { QuoteItem } from '../types/api';

function position(code: string, quantity: number, price: number, averageCost = price): TradeInfo {
  return {
    id: 1,
    code,
    name: code,
    action: 'buy',
    price,
    quantity,
    quantity_known: quantity > 0,
    average_cost: averageCost,
    signal: '',
    ktype: 'day',
    reason: '',
    created_at: '2026-12-10T10:00:00+08:00',
  };
}

function quote(code: string, price: number): QuoteItem {
  return {
    Code: code,
    Name: code,
    Price: price,
    Open: price,
    High: price,
    Low: price,
    LastClose: price,
    Volume: 0,
    Amount: 0,
    SVol: 0,
    BVol: 0,
  };
}

const positions = [
  position('600000', 1200, 32.10),
  position('000001', 200, 148.60),
  position('000002', 800, 17.80),
];

const quotes: Record<string, QuoteItem> = {
  '600000': quote('600000', 37.94),
  '000001': quote('000001', 136.20),
  // 000002 无行情：按成本计
};

describe('portfolioSummary', () => {
  it('按数量加权计算成本、市值与盈亏（验收用例）', () => {
    const summary = portfolioSummary(positions, quotes);
    expect(summary.totalCost).toBeCloseTo(82480, 2);
    expect(summary.currentValue).toBeCloseTo(87008, 2);
    expect(summary.totalProfit).toBeCloseTo(4528, 2);
    expect(summary.totalProfitPct).toBeCloseTo(5.49, 2);
    expect(summary.noQuoteCount).toBe(1);
    expect(summary.unknownQuantityCount).toBe(0);
  });

  it('空仓不产生 NaN / Infinity', () => {
    const summary = portfolioSummary([], {});
    expect(summary.totalCost).toBe(0);
    expect(summary.currentValue).toBe(0);
    expect(summary.totalProfit).toBe(0);
    expect(Number.isFinite(summary.totalProfitPct)).toBe(true);
    expect(summary.totalProfitPct).toBe(0);
  });

  it('数量未知时显式计数，不静默按 0 参与统计', () => {
    const unknown = [position('600000', 0, 32.10, 32.10)];
    const summary = portfolioSummary(unknown, { '600000': quote('600000', 37.94) });
    expect(summary.unknownQuantityCount).toBe(1);
    expect(summary.totalCost).toBe(0);
    expect(summary.totalProfit).toBe(0);
    expect(summary.totalProfitPct).toBe(0);
  });

  it('非法价格不产生 NaN / Infinity', () => {
    const broken = [position('600000', 100, 0, 0), position('000001', -5, 10, 10)];
    const summary = portfolioSummary(broken, { '600000': quote('600000', 12) });
    expect(summary.totalCost).toBe(0);
    expect(Number.isFinite(summary.currentValue)).toBe(true);
    expect(Number.isFinite(summary.totalProfitPct)).toBe(true);
  });
});

describe('positionMetrics', () => {
  it('无行情按成本计，盈亏为空并标记无行情', () => {
    const metrics = positionMetrics(positions[2], undefined);
    expect(metrics.hasQuote).toBe(false);
    expect(metrics.cost).toBeCloseTo(14240, 2);
    expect(metrics.marketValue).toBeCloseTo(14240, 2);
    expect(metrics.profit).toBeNull();
    expect(metrics.profitPct).toBeNull();
  });

  it('有行情按数量计算单只盈亏', () => {
    const metrics = positionMetrics(positions[0], quotes['600000']);
    expect(metrics.hasQuote).toBe(true);
    expect(metrics.cost).toBeCloseTo(38520, 2);
    expect(metrics.marketValue).toBeCloseTo(45528, 2);
    expect(metrics.profit).toBeCloseTo(7008, 2);
    expect(metrics.profitPct).toBeCloseTo(18.19, 2);
  });

  it('成本用加权成本而不是最近一笔成交价', () => {
    const metrics = positionMetrics(position('600000', 2000, 40, 35), quote('600000', 42));
    expect(metrics.costPrice).toBe(35);
    expect(metrics.cost).toBeCloseTo(70000, 2);
    expect(metrics.marketValue).toBeCloseTo(84000, 2);
    expect(metrics.profit).toBeCloseTo(14000, 2);
  });

  it('数量未知但有行情时，盈亏金额为空而非 0', () => {
    const metrics = positionMetrics(position('600000', 0, 32.10), quote('600000', 37.94));
    expect(metrics.quantityKnown).toBe(false);
    expect(metrics.hasQuote).toBe(true);
    expect(metrics.cost).toBe(0);
    expect(metrics.profit).toBeNull();
  });

  it('后端标记未知时即使 quantity 有值也不拼出精确成本', () => {
    const mixed: TradeInfo = { ...position('600000', 1000, 30), quantity_known: false };
    const metrics = positionMetrics(mixed, quote('600000', 37.94));
    expect(metrics.quantityKnown).toBe(false);
    expect(metrics.cost).toBe(0);
    expect(metrics.marketValue).toBe(0);
    expect(metrics.profit).toBeNull();
  });
});
