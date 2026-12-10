import type { TradeInfo } from '../api/client';
import type { QuoteItem } from '../types/api';

/** 只接受有限正数，避免数量或价格缺失时算出 NaN / Infinity。 */
function positive(value: number | undefined | null): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : 0;
}

export interface PositionMetrics {
  /** 有效股数；0 表示数量未知 */
  quantity: number;
  quantityKnown: boolean;
  /** 买入加权成本（单股） */
  costPrice: number;
  /** 成本 = 数量 × 加权成本；数量未知时为 0，不参与统计 */
  cost: number;
  /** 市值：有行情按现价计，无行情按成本计；数量未知时为 0 */
  marketValue: number;
  /** 盈亏金额；无行情或数量未知时为 null，不拿成本价冒充现价 */
  profit: number | null;
  /** 盈亏比例；无有效成本或行情时为 null */
  profitPct: number | null;
  hasQuote: boolean;
  quotePrice: number | null;
}

export interface PortfolioSummary {
  totalCost: number;
  currentValue: number;
  totalProfit: number;
  totalProfitPct: number;
  noQuoteCount: number;
  unknownQuantityCount: number;
}

export function positionMetrics(position: TradeInfo, quote?: QuoteItem): PositionMetrics {
  // 后端显式标记未知时按未知处理；旧响应缺字段时退回按股数判断。
  const quantityKnown = position.quantity_known !== false && positive(position.quantity) > 0;
  const quantity = quantityKnown ? position.quantity : 0;
  // 持仓成本用后端汇总的加权成本；历史记录没有该字段时回退到成交价。
  const costPrice = positive(position.average_cost ?? position.price);
  const quotePrice = quote && Number.isFinite(quote.Price) && quote.Price > 0 ? quote.Price : null;
  const hasQuote = quotePrice !== null;
  const cost = quantityKnown ? costPrice * quantity : 0;
  const marketValue = quantityKnown ? (quotePrice ?? costPrice) * quantity : 0;

  return {
    quantity,
    quantityKnown,
    costPrice,
    cost,
    marketValue,
    profit: hasQuote && quantityKnown ? marketValue - cost : null,
    profitPct: hasQuote && costPrice > 0 ? ((quotePrice! - costPrice) / costPrice) * 100 : null,
    hasQuote,
    quotePrice,
  };
}

/** 组合统计：按数量加权；数量未知不参与金额统计，无行情按成本计。 */
export function portfolioSummary(positions: TradeInfo[], quotes: Record<string, QuoteItem>): PortfolioSummary {
  let totalCost = 0;
  let currentValue = 0;
  let noQuoteCount = 0;
  let unknownQuantityCount = 0;

  for (const position of positions) {
    const metrics = positionMetrics(position, quotes[position.code]);
    totalCost += metrics.cost;
    currentValue += metrics.marketValue;
    if (!metrics.hasQuote) noQuoteCount += 1;
    if (!metrics.quantityKnown) unknownQuantityCount += 1;
  }

  const totalProfit = currentValue - totalCost;
  const totalProfitPct = totalCost > 0 ? (totalProfit / totalCost) * 100 : 0;
  return { totalCost, currentValue, totalProfit, totalProfitPct, noQuoteCount, unknownQuantityCount };
}
