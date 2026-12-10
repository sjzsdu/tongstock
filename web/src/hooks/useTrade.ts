import { useState, useCallback } from 'react';
import { api } from '../api/client';
import type { TradeInfo } from '../types/screen';
import type { ScreenResult } from '../types/api';

interface UseTradeReturn {
  trades: Record<string, TradeInfo>;
  /** 按代码汇总的净持仓，数量未知的持仓 quantity_known 为 false */
  positions: Record<string, TradeInfo>;
  tradingLoading: boolean;
  loadTrades: (codes: string[]) => Promise<void>;
  handleBuy: (result: ScreenResult) => { canBuy: boolean; reason?: string };
  handleSell: (result: ScreenResult) => { canSell: boolean; reason?: string };
  confirmTrade: (result: ScreenResult, action: 'buy' | 'sell', ktype: string, reason: string, quantity: number) => Promise<{ success: boolean; message: string }>;
}

export function useTrade(): UseTradeReturn {
  const [trades, setTrades] = useState<Record<string, TradeInfo>>({});
  const [positions, setPositions] = useState<Record<string, TradeInfo>>({});
  const [tradingLoading, setTradingLoading] = useState(false);

  const loadPositions = useCallback(async () => {
    try {
      const response = await api.tradePositions();
      const byCode: Record<string, TradeInfo> = {};
      for (const position of response.positions || []) byCode[position.code] = position;
      setPositions(byCode);
    } catch {
      setPositions({});
    }
  }, []);

  const loadTrades = useCallback(async (codes: string[]) => {
    if (codes.length === 0) return;
    try {
      const response = await api.trades(codes.join(','));
      setTrades(response);
    } catch {
      setTrades({});
    }
    void loadPositions();
  }, [loadPositions]);

  const handleBuy = useCallback((result: ScreenResult) => {
    const currentTrade = trades[result.code];
    if (currentTrade && currentTrade.action === 'buy') {
      return { canBuy: false, reason: '已持有该股票' };
    }
    const close = result.last?.Close || 0;
    if (close <= 0) {
      return { canBuy: false, reason: '无法获取当前价格' };
    }
    return { canBuy: true };
  }, [trades]);

  const handleSell = useCallback((result: ScreenResult) => {
    const currentTrade = trades[result.code];
    if (!currentTrade || currentTrade.action !== 'buy') {
      return { canSell: false, reason: '未持有该股票' };
    }
    // 数量来自 /api/trades/positions 的净股数，不用单笔成交数量冒充持仓。
    const position = positions[result.code];
    if (!position || !position.quantity_known || position.quantity <= 0) {
      return { canSell: false, reason: '持仓数量未知，无法卖出' };
    }
    const close = result.last?.Close || 0;
    if (close <= 0) {
      return { canSell: false, reason: '无法获取当前价格' };
    }
    return { canSell: true };
  }, [trades, positions]);

  const confirmTrade = useCallback(async (
    result: ScreenResult,
    action: 'buy' | 'sell',
    ktype: string,
    reason: string,
    quantity: number
  ): Promise<{ success: boolean; message: string }> => {
    if (action === 'sell') {
      const position = positions[result.code];
      if (!position || !position.quantity_known || position.quantity <= 0) {
        return { success: false, message: '持仓数量未知，无法卖出' };
      }
    }
    const close = result.last?.Close || 0;
    setTradingLoading(true);
    try {
      const signalStr = JSON.stringify({ date: result.date, states: result.states });
      await api.tradeCreate({
        code: result.code,
        name: result.name || '',
        action,
        price: close,
        quantity,
        signal: signalStr,
        ktype,
        reason,
      });

      if (action === 'buy') {
        await loadTrades([result.code]);
        return { success: true, message: `买入成功 @ ${close.toFixed(2)}` };
      } else {
        const position = positions[result.code];
        const profitPct = position.average_cost > 0 ? (close - position.average_cost) / position.average_cost * 100 : null;
        const profitText = profitPct === null ? '盈亏未知' : `${profitPct >= 0 ? '+' : ''}${profitPct.toFixed(2)}%`;
        await loadTrades([result.code]);
        return { success: true, message: `卖出成功 @ ${close.toFixed(2)} (${profitText})` };
      }
    } catch {
      return { success: false, message: `${action === 'buy' ? '买入' : '卖出'}失败` };
    } finally {
      setTradingLoading(false);
    }
  }, [positions, loadTrades]);

  return { trades, positions, tradingLoading, loadTrades, handleBuy, handleSell, confirmTrade };
}
