import type { TradeInfo } from '../api/client';
import type { QuoteItem } from '../types/api';

/** 只接受有限正数，避免数量或价格缺失时算出 NaN / Infinity。 */
function positive(value: number | undefined): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : 0;
}

export interface PositionMetrics {
  /** 有效股数；0 表示数量未知 */
  quantity: number;
  /** 成本 = 数量 × 买入价 */
  cost: number;
  /** 市值：有行情按现价计，无行情按成本计 */
  marketValue: number;
  /** 盈亏金额；无行情时为 null，不拿成本价冒充现价 */
  profit: number | null;
  /** 盈亏比例；无行情时为 null */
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
}

export function positionMetrics(position: TradeInfo, quote?: QuoteItem): PositionMetrics {
  const quantity = positive(position.quantity);
  const costPrice = positive(position.price);
  const quotePrice = quote && Number.isFinite(quote.Price) && quote.Price > 0 ? quote.Price : null;
  const hasQuote = quotePrice !== null;
  const cost = costPrice * quantity;
  const marketValue = (quotePrice ?? costPrice) * quantity;

  return {
    quantity,
    cost,
    marketValue,
    profit: hasQuote ? marketValue - cost : null,
    profitPct: hasQuote && cost > 0 ? ((marketValue - cost) / cost) * 100 : null,
    hasQuote,
    quotePrice,
  };
}

/** 组合统计：所有金额与比例均按数量加权；空仓返回全 0，无行情按成本计。 */
export function portfolioSummary(positions: TradeInfo[], quotes: Record<string, QuoteItem>): PortfolioSummary {
  let totalCost = 0;
  let currentValue = 0;
  let noQuoteCount = 0;

  for (const position of positions) {
    const metrics = positionMetrics(position, quotes[position.code]);
    totalCost += metrics.cost;
    currentValue += metrics.marketValue;
    if (!metrics.hasQuote) noQuoteCount += 1;
  }

  const totalProfit = currentValue - totalCost;
  const totalProfitPct = totalCost > 0 ? (totalProfit / totalCost) * 100 : 0;
  return { totalCost, currentValue, totalProfit, totalProfitPct, noQuoteCount };
}
