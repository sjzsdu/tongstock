import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { createChart, createSeriesMarkers, CandlestickSeries, HistogramSeries, LineSeries, type IChartApi, type AutoscaleInfo, type Time } from 'lightweight-charts';
import type { KlineItem, IndicatorData, StateSeriesResponse } from '../../types/api';
import StateBandOverlay from './StateBandOverlay';
import { addStateBands } from './stateBands';
import { formatDateTime, formatTdxDate } from '../../lib/datetime';
import { PRICE_PALETTE } from '../../lib/palette';

interface Props {
  /** 股票代码与 K 线类型：状态序列按需拉取判定依据时要用（指数页不传）。 */
  code?: string;
  focusDate?: string;
  ktype?: string;
  klines: KlineItem[];
  indicator?: IndicatorData;
  mainOverlay: string;
  subPanel?: string;
  /** 逐日四维状态时序：有值就在主图底部叠加状态带图层。 */
  stateSeries?: StateSeriesResponse | null;
  /** 状态带的加载/失败提示（首次拉全历史较慢、或超时需先同步）。 */
  stateHint?: React.ReactNode;
  observation?: { baseline:number;target?:number;signalDate:string;hitDate?:string };

}

interface HoverInfo {
  time: string;
  open: number;
  high: number;
  low: number;
  close: number;
  volume: number;
  pct: number;
  ma: Record<string, number>;
  macd?: { dif: number; dea: number; hist: number };
  kdj?: { k: number; d: number; j: number };
  boll?: { upper: number; middle: number; lower: number };
  rsi?: Record<string, number>;
}

function isIntradayKline(klines: KlineItem[]): boolean {
  return new Set(klines.map((item) => item.Time?.slice(0, 10))).size < klines.length;
}

function toTime(dateStr: string | undefined, intraday: boolean): Time | null {
  if (!dateStr) return null;
  if (intraday) {
    const normalized = dateStr.includes(' ') ? dateStr.replace(' ', 'T') : dateStr;
    const ts = Math.floor(new Date(normalized).getTime() / 1000);
    if (Number.isFinite(ts)) return ts as Time;
    return null;
  }
  const day = dateStr.slice(0, 10);
  return /^\d{4}-\d{2}-\d{2}$/.test(day) ? day as Time : null;
}

/**
 * 十字光标的 time 归一成和 `toTime()` 同一套 key：
 * 日线可能是 'YYYY-MM-DD' 或 BusinessDay 对象，分钟线是秒级数字。
 * 统一成字符串后才能用 Map 做 O(1) 反查，不必每帧扫一遍整段 K 线。
 */
function timeKeyOf(time: Time | undefined | null): string | null {
  if (time === null || time === undefined) return null;
  if (typeof time === 'string') return time;
  if (typeof time === 'number') return String(time);
  const day = time as unknown as { year?: number; month?: number; day?: number };
  if (typeof day.year === 'number' && typeof day.month === 'number' && typeof day.day === 'number') {
    return `${day.year}-${String(day.month).padStart(2, '0')}-${String(day.day).padStart(2, '0')}`;
  }
  return null;
}

function formatKlineTime(dateStr: string | undefined, intraday: boolean): string {
  if (!dateStr) return '-';
  return intraday ? formatDateTime(dateStr) : formatTdxDate(dateStr);
}

function toFiniteNumber(value: unknown): number | null {
  if (typeof value === 'number' && Number.isFinite(value)) return value;
  if (typeof value === 'string' && value.trim() !== '') {
    const n = Number(value);
    if (Number.isFinite(n)) return n;
  }
  return null;
}

function safeTime(klines: KlineItem[], i: number, intraday: boolean): Time | null {
  const t = klines[i]?.Time;
  return toTime(t, intraday);
}

function safeData(values: unknown[] | undefined, klines: KlineItem[], intraday: boolean): { time: Time; value: number }[] {
  const data: { time: Time; value: number }[] = [];
  if (!Array.isArray(values)) return data;
  for (let i = 0; i < values.length && i < klines.length; i++) {
    const time = safeTime(klines, i, intraday);
    const value = toFiniteNumber(values[i]);
    if (time !== null && value !== null) data.push({ time, value });
  }
  return data;
}

function fmtN(v: number, d = 2): string {
  return typeof v === 'number' && !isNaN(v) ? v.toFixed(d) : '-';
}

function fmtPct(v: number): string {
  if (typeof v !== 'number' || isNaN(v)) return '-';
  const sign = v > 0 ? '+' : '';
  return `${sign}${v.toFixed(2)}%`;
}

/** 工具提示与光标之间的间距、以及离视口边缘的最小安全距离。 */
const TIP_GAP = 16;
const TIP_PAD = 8;

export default function CandlestickChart({ code, ktype, klines, indicator, mainOverlay, subPanel, stateSeries, stateHint, focusDate, observation }: Props) {
  const mainRef = useRef<HTMLDivElement>(null);
  const subRef = useRef<HTMLDivElement>(null);
  const chartRefs = useRef<IChartApi[]>([]);
  const [hover, setHover] = useState<HoverInfo | null>(null);
  // 状态带读数跟随十字光标所在的交易日，保证状态带图例与 K 线始终是「同一天」。
  const [hoverDate, setHoverDate] = useState<string | undefined>(undefined);
  // 已经展示过的 bar 下标：鼠标在同一根 bar 上移动时不重复 setState，
  // 避免每个像素都触发一次 React 重渲染（重渲染会让 tooltip 重新挂载、观感发飘）。
  const hoverIndexRef = useRef(-1);
  // tooltip 走 fixed + 直写 transform：不参与文档流，也就不会因为「提示框比页面高」
  // 撑出滚动条、把整块图表挤出宽度变化。
  const tooltipRef = useRef<HTMLDivElement>(null);
  const pointerRef = useRef<{ x: number; y: number }>({ x: 0, y: 0 });
  const rafRef = useRef(0);
  // 同一只股票 / 同一周期重建图表时沿用上次的缩放区间，数据刷新不会把视野弹回默认窗口。
  // 同时记住当时的数据根数：切周期时 effect 会先用「上一份数据」跑一遍，
  // 那种区间换到真正的新数据上会指到完全不同的年份，必须靠长度比对才敢用。
  const rangeRef = useRef<{ key: string; len: number; range: { from: number; to: number } | null }>({ key: '', len: 0, range: null });

  const MAIN_H = 320;
  const SUB_H = 150;

  const chartKlines = useMemo(() => {
    const intraday = isIntradayKline(klines);
    const seen = new Set<string>();
    const cleaned: KlineItem[] = [];
    for (const k of klines) {
      const time = toTime(k.Time, intraday);
      if (time === null) continue;
      const key = String(time);
      if (seen.has(key)) continue;
      const open = toFiniteNumber(k.Open);
      const high = toFiniteNumber(k.High);
      const low = toFiniteNumber(k.Low);
      const close = toFiniteNumber(k.Close);
      const volume = toFiniteNumber(k.Volume) ?? 0;
      const amount = toFiniteNumber(k.Amount) ?? 0;
      if ([open, high, low, close].some((v) => v === null)) continue;
      if (high! < low!) continue;
      seen.add(key);
      cleaned.push({ ...k, Open: open!, High: high!, Low: low!, Close: close!, Volume: volume, Amount: amount });
    }
    return cleaned;
  }, [klines]);

  const clearHover = useCallback(() => {
    if (hoverIndexRef.current === -1) return;
    hoverIndexRef.current = -1;
    setHover(null);
    setHoverDate(undefined);
  }, []);

  /** 把 tooltip 摆到光标右下方；贴边时翻到另一侧，并夹在视口内。 */
  const placeTooltip = useCallback(() => {
    const node = tooltipRef.current;
    if (!node) return;
    const { x, y } = pointerRef.current;
    const width = node.offsetWidth;
    const height = node.offsetHeight;
    let left = x + TIP_GAP;
    if (left + width > window.innerWidth - TIP_PAD) left = x - TIP_GAP - width;
    if (left < TIP_PAD) left = TIP_PAD;
    let top = y + TIP_GAP;
    if (top + height > window.innerHeight - TIP_PAD) top = y - TIP_GAP - height;
    if (top < TIP_PAD) top = TIP_PAD;
    node.style.transform = `translate3d(${Math.round(left)}px, ${Math.round(top)}px, 0)`;
  }, []);

  useEffect(() => {
    if (chartKlines.length === 0) return;
    const charts: IChartApi[] = [];
    chartRefs.current = [];
    const intraday = isIntradayKline(chartKlines);
    const rangeKey = `${code ?? ''}|${ktype ?? ''}`;
    // 图表重建后旧的光标信息已失效，先复位，等新的 crosshair 事件再填。
    hoverIndexRef.current = -1;

    const indexByTime = new Map<string, number>();
    chartKlines.forEach((k, i) => {
      const time = toTime(k.Time, intraday);
      if (time !== null) indexByTime.set(String(time), i);
    });

    const makeChart = (container: HTMLDivElement | null, h: number): IChartApi | null => {
      if (!container) return null;
      const chart = createChart(container, {
        width: container.clientWidth,
        height: h,
        layout: {
          background: { color: '#0f172a' },
          // 坐标轴刻度是正文尺寸的文字：#64748b 压在 #0f172a 上只有 3.75:1，
          // 与 FinanceTrendChart 一起统一到 6.96:1 的那一档
          textColor: '#94a3b8',
          fontFamily: 'system-ui, sans-serif',
        },
        grid: {
          vertLines: { color: '#1e293b' },
          horzLines: { color: '#1e293b' },
        },
        crosshair: {
          mode: 1,
          vertLine: { color: '#3b82f6', width: 1, style: 2, labelBackgroundColor: '#3b82f6' },
          horzLine: { color: '#3b82f6', width: 1, style: 2, labelBackgroundColor: '#3b82f6' },
        },
        // 主图底部让出 4 条状态带的位置（StateBandOverlay 的泳道占 0.872~1.0），
        // 量柱相应上移，保证「K线 + 量 + 状态带」在同一张图里互不遮挡。
        rightPriceScale: { borderColor: '#334155', scaleMargins: h === MAIN_H ? { top: 0.04, bottom: 0.34 } : { top: 0.1, bottom: 0.1 } },
        timeScale: { borderColor: '#334155', timeVisible: intraday, secondsVisible: false, rightOffset: 5 },
      });
      charts.push(chart);
      return chart;
    };

    // Main chart
    const mainChart = makeChart(mainRef.current, MAIN_H);
    if (mainChart) {
      const candleSeries = mainChart.addSeries(CandlestickSeries, {
        upColor: PRICE_PALETTE.up, downColor: PRICE_PALETTE.down,
        borderUpColor: PRICE_PALETTE.up, borderDownColor: PRICE_PALETTE.down,
        wickUpColor: PRICE_PALETTE.up, wickDownColor: PRICE_PALETTE.down,
        autoscaleInfoProvider: observation ? (base: () => AutoscaleInfo | null) => {
          const info = base();
          if (!info || !info.priceRange) return info;
          const bounds = [observation.baseline, observation.target].filter((value): value is number => value != null && Number.isFinite(value) && value > 0);
          return {
            ...info,
            priceRange: {
              minValue: Math.min(info.priceRange.minValue, ...bounds),
              maxValue: Math.max(info.priceRange.maxValue, ...bounds),
            },
          };
        } : undefined,
      });

      const candleData = chartKlines.map(k => ({
        time: toTime(k.Time, intraday)!,
        open: k.Open, high: k.High, low: k.Low, close: k.Close,
      }));
      candleSeries.setData(candleData);
      if (observation) {
        candleSeries.createPriceLine({price:observation.baseline,color:'#3b82f6',lineWidth:2,lineStyle:2,axisLabelVisible:true,title:'冻结基准'});
        if (observation.target != null && Number.isFinite(observation.target)) candleSeries.createPriceLine({price:observation.target,color:'#f59e0b',lineWidth:2,lineStyle:2,axisLabelVisible:true,title:`冻结目标 ${observation.target.toFixed(4)}`});
        const markers = [{time:observation.signalDate as Time,position:'belowBar' as const,color:'#60a5fa',shape:'arrowUp' as const,text:'选股基准'}];
        if (observation.hitDate) markers.push({time:observation.hitDate as Time,position:'belowBar',color:'#fbbf24',shape:'arrowUp',text:'观测达标'});
        const availableDates = new Set(candleData.map(bar => String(bar.time)));
        createSeriesMarkers(candleSeries, markers
          .filter(marker => availableDates.has(String(marker.time)))
          .sort((a, b) => String(a.time).localeCompare(String(b.time))));
      }


      const volumeSeries = mainChart.addSeries(HistogramSeries, {
        priceFormat: { type: 'volume' },
        priceScaleId: '',
      });
      volumeSeries.priceScale().applyOptions({ scaleMargins: { top: 0.685, bottom: 0.135 } });
      volumeSeries.setData(chartKlines.map(k => ({
        time: toTime(k.Time, intraday)!,
        value: k.Volume,
        color: k.Close >= k.Open ? 'rgba(239,68,68,0.35)' : 'rgba(34,197,94,0.35)',
      })));

      // MA lines on main chart
      if (mainOverlay === 'MA' && indicator?.ma) {
        const maColors: Record<string, string> = { '5': '#f59e0b', '10': '#3b82f6', '20': '#8b5cf6', '60': '#ec4899', '120': '#06b6d4' };
        for (const [period, values] of Object.entries(indicator.ma)) {
          const color = maColors[period];
          if (!color || !Array.isArray(values)) continue;
          const series = mainChart.addSeries(LineSeries, { color, lineWidth: 1, priceLineVisible: false, lastValueVisible: false });
          const data = [];
          for (let j = 0; j < values.length && j < chartKlines.length; j++) {
            const time = safeTime(chartKlines, j, intraday);
            const value = toFiniteNumber(values[j]);
            if (value !== null && value > 0 && time) data.push({ time, value });
          }
          series.setData(data);
        }
      }

      if (mainOverlay === 'BOLL' && indicator?.boll) {
        const bollColors = { Upper: '#ef4444', Middle: '#f59e0b', Lower: '#22c55e' };
        for (const [key, color] of Object.entries(bollColors)) {
          const values = indicator.boll[key as keyof typeof indicator.boll] as number[];
          if (!Array.isArray(values)) continue;
          const series = mainChart.addSeries(LineSeries, { color, lineWidth: 1, priceLineVisible: false, lastValueVisible: false });
          series.setData(safeData(values, chartKlines, intraday));
        }
      }

      // 状态带图层：与 K 线共用时间轴，缩放到哪一天都能逐日对照。
      if (stateSeries) {
        addStateBands({ chart: mainChart, klines: chartKlines, series: stateSeries });
      }

      // Crosshair move for hover info
      mainChart.subscribeCrosshairMove((param) => {
        const key = timeKeyOf(param.time);
        const idx = key === null ? undefined : indexByTime.get(key);
        if (idx === undefined) { clearHover(); return; }
        // 同一根 bar 内的连续 mousemove 直接跳过：读数不变，重渲染没有必要。
        if (hoverIndexRef.current === idx) return;
        hoverIndexRef.current = idx;
        const k = chartKlines[idx];
        // 日线用日期；60 分必须保留 bar 时间，否则一天 4 根会全部落到同一个 key。
        setHoverDate(intraday ? k.Time : (k.Time ?? '').slice(0, 10));
        const prev = idx > 0 ? chartKlines[idx - 1].Close : k.Close;
        const pct = prev > 0 ? (k.Close - prev) / prev * 100 : 0;
        const ma: Record<string, number> = {};
        if (indicator?.ma) {
          for (const [p, v] of Object.entries(indicator.ma)) {
            if (v[idx] > 0) ma[p] = v[idx];
          }
        }
        const rsi: Record<string, number> = {};
        if (indicator?.rsi) {
          for (const [p, v] of Object.entries(indicator.rsi)) {
            if (v[idx]) rsi[p] = v[idx];
          }
        }
        setHover({
          time: formatKlineTime(k.Time, intraday),
          open: k.Open, high: k.High, low: k.Low, close: k.Close, volume: k.Volume, pct,
          ma,
          macd: indicator?.macd && Array.isArray(indicator.macd.DIF) && Array.isArray(indicator.macd.DEA) && Array.isArray(indicator.macd.Hist)
            ? { dif: indicator.macd.DIF[idx], dea: indicator.macd.DEA[idx], hist: indicator.macd.Hist[idx] }
            : undefined,
          kdj: indicator?.kdj && Array.isArray(indicator.kdj.K) && Array.isArray(indicator.kdj.D) && Array.isArray(indicator.kdj.J)
            ? { k: indicator.kdj.K[idx], d: indicator.kdj.D[idx], j: indicator.kdj.J[idx] }
            : undefined,
          boll: indicator?.boll && Array.isArray(indicator.boll.Upper) && Array.isArray(indicator.boll.Middle) && Array.isArray(indicator.boll.Lower)
            ? { upper: indicator.boll.Upper[idx], middle: indicator.boll.Middle[idx], lower: indicator.boll.Lower[idx] }
            : undefined,
          rsi: Object.keys(rsi).length > 0 ? rsi : undefined,
        });
      });
    }

    // MACD sub-panel
    if (subPanel && subRef.current) {
      const subChart = makeChart(subRef.current, SUB_H);
      if (subChart) {
        const macd = indicator?.macd;
        const hasMacd = !!macd && Array.isArray(macd.DIF) && Array.isArray(macd.DEA) && Array.isArray(macd.Hist);
        if (subPanel === 'MACD' && hasMacd) {
          subChart.addSeries(LineSeries, { color: '#f59e0b', lineWidth: 1, priceLineVisible: false, lastValueVisible: false })
            .setData(safeData(macd.DIF, chartKlines, intraday));
          subChart.addSeries(LineSeries, { color: '#3b82f6', lineWidth: 1, priceLineVisible: false, lastValueVisible: false })
            .setData(safeData(macd.DEA, chartKlines, intraday));
          const histData: { time: Time; value: number; color: string }[] = [];
          for (let i = 0; i < macd.Hist.length && i < chartKlines.length; i++) {
            const time = safeTime(chartKlines, i, intraday);
            const value = toFiniteNumber(macd.Hist[i]);
            if (time && value !== null) histData.push({ time, value, color: value >= 0 ? 'rgba(239,68,68,0.6)' : 'rgba(34,197,94,0.6)' });
          }
          subChart.addSeries(HistogramSeries, { priceLineVisible: false, lastValueVisible: false }).setData(histData);
        }

        if (subPanel === 'KDJ' && indicator?.kdj) {
          const addLine = (values: number[], color: string) => {
            subChart.addSeries(LineSeries, { color, lineWidth: 1, priceLineVisible: false, lastValueVisible: false })
              .setData(safeData(values, chartKlines, intraday));
          };
          addLine(indicator.kdj.K, '#f59e0b');
          addLine(indicator.kdj.D, '#3b82f6');
          addLine(indicator.kdj.J, '#ef4444');
        }

        if (subPanel === 'RSI' && indicator?.rsi) {
          const rsiColors = ['#f59e0b', '#3b82f6', '#8b5cf6', '#ec4899'];
          let ci = 0;
          for (const [, values] of Object.entries(indicator.rsi)) {
            subChart.addSeries(LineSeries, { color: rsiColors[ci++ % rsiColors.length], lineWidth: 1, priceLineVisible: false, lastValueVisible: false })
              .setData(safeData(values, chartKlines, intraday));
          }
        }
      }
    }

    // 记录主图的缩放区间：副图跟随，同时供下次重建（数据刷新 / 切主图指标）复原视野。
    // 空数据或图表尚未布局时 lightweight-charts 会给出退化区间（to <= from），
    // 这种值一旦被存下来、下次 setVisibleLogicalRange 就会触发库内断言，所以只收有效区间。
    if (mainChart) {
      mainChart.timeScale().subscribeVisibleLogicalRangeChange(() => {
        const range = mainChart.timeScale().getVisibleLogicalRange();
        if (!range || !Number.isFinite(range.from) || !Number.isFinite(range.to) || range.to <= range.from) return;
        for (let i = 1; i < charts.length; i++) {
          charts[i].timeScale().setVisibleLogicalRange(range);
        }
        rangeRef.current = { key: rangeKey, len: chartKlines.length, range: { from: range.from, to: range.to } };
      });
    }

    chartRefs.current = charts;

    const visibleBars = Math.max(80, Math.floor((mainRef.current?.clientWidth || 1000) / 7));
    // 指定了 focusDate 时以它居中；否则优先沿用同一只股票的旧视野，避免刷新把缩放弹回去。
    // 复原前再校验一次区间：换周期时可能拿到「上一份数据」算出来的范围，越界就不能直接用。
    const savedEntry = !focusDate && rangeRef.current.key === rangeKey ? rangeRef.current : null;
    // 只有「同一份数据的自然增长」（例如当天新增一根 bar）才复原旧视野；
    // 数据根数差太多的，说明是切周期时的中间态，直接走默认窗口。
    const savedRange = savedEntry && savedEntry.range
      && Math.abs(chartKlines.length - savedEntry.len) <= 20
      ? savedEntry.range
      : null;
    if (savedRange && Number.isFinite(savedRange.from) && Number.isFinite(savedRange.to)
      && savedRange.to > savedRange.from && savedRange.from < chartKlines.length) {
      const from = Math.max(0, savedRange.from);
      const to = Math.min(chartKlines.length + 5, savedRange.to);
      charts.forEach(c => c.timeScale().setVisibleLogicalRange({ from, to }));
    } else {
      const focusIndex = chartKlines.findIndex((k) => k.Time?.slice(0, 10) === focusDate);
      const right = focusIndex >= 0 ? focusIndex + Math.floor(visibleBars / 2) : chartKlines.length;
      charts.forEach(c => c.timeScale().setVisibleLogicalRange({ from: Math.max(0, right - visibleBars), to: right }));
    }

    // 宽度跟随容器，而不是只跟随 window resize：
    // 抽屉开合、全屏切换、滚动条出现都会改变容器宽度，只监听 window 会让画布停在旧宽度上（右侧被裁、看着像跳动）。
    let lastWidth = -1;
    const resizeObserver = new ResizeObserver((entries) => {
      const width = Math.round(entries[0]?.contentRect.width ?? 0);
      if (width <= 0 || width === lastWidth) return;
      lastWidth = width;
      charts.forEach((c, i) => {
        const container = [mainRef, subRef][i]?.current;
        if (container && container.clientWidth > 0) c.applyOptions({ width: container.clientWidth });
      });
    });
    [mainRef.current, subRef.current].forEach((container) => {
      if (container) resizeObserver.observe(container);
    });

    return () => {
      resizeObserver.disconnect();
      charts.forEach(c => c.remove());
    };
  }, [chartKlines, indicator, mainOverlay, subPanel, stateSeries, focusDate, observation, clearHover, code, ktype]);

  useEffect(() => {
    const container = mainRef.current;
    if (!container) return;
    const handleMouseMove = (e: MouseEvent) => {
      pointerRef.current = { x: e.clientX, y: e.clientY };
      if (rafRef.current) return;
      rafRef.current = requestAnimationFrame(() => {
        rafRef.current = 0;
        placeTooltip();
      });
    };
    const handleLeave = () => {
      if (rafRef.current) {
        cancelAnimationFrame(rafRef.current);
        rafRef.current = 0;
      }
    };
    container.addEventListener('mousemove', handleMouseMove, { passive: true });
    container.addEventListener('mouseleave', handleLeave, { passive: true });
    return () => {
      container.removeEventListener('mousemove', handleMouseMove);
      container.removeEventListener('mouseleave', handleLeave);
      if (rafRef.current) {
        cancelAnimationFrame(rafRef.current);
        rafRef.current = 0;
      }
    };
  }, [placeTooltip]);

  // tooltip 内容变化（例如 MA/MACD 行数不同）会改变尺寸，挂载后重新夹一次边。
  useEffect(() => {
    if (hover) placeTooltip();
  }, [hover, placeTooltip]);

  const focusedIndex = chartKlines.findIndex((k) => k.Time?.slice(0, 10) === focusDate);
  const readoutIndex = focusedIndex >= 0 ? focusedIndex : chartKlines.length - 1;
  const last = chartKlines[readoutIndex];
  const previous = chartKlines[readoutIndex - 1];
  const intraday = isIntradayKline(chartKlines);
  // 静态读数默认停在 focusDate 的第一根 bar（60 分即 10:30）；状态带必须用同一个 bar 的 time。
  const focusStateKey = intraday && focusedIndex >= 0 ? chartKlines[focusedIndex].Time : focusDate;
  const defaultPct = last && previous?.Close ? ((last.Close - previous.Close) / previous.Close * 100) : 0;
  const h = hover;
  // 悬停时顶部读数跟随当前 bar，避免浮层已是 11-11 14:00 而读数还停在 focusDate 的 10:30。
  const readoutTime = h ? h.time : formatKlineTime(last?.Time, intraday);
  const readoutOpen = h ? h.open : last?.Open;
  const readoutHigh = h ? h.high : last?.High;
  const readoutLow = h ? h.low : last?.Low;
  const readoutClose = h ? h.close : last?.Close;
  const readoutPct = h ? h.pct : defaultPct;

  return (
    <div className="relative">
      {/* 读数条固定一行高度（h-7 + nowrap）：悬停时数字位数变化、屏幕略窄都不会换行，
          因而不会把下面的画布顶下去。 */}
      <div className="bg-slate-900 border border-slate-800 border-b-0 rounded-t-lg px-3 h-7 flex items-center gap-x-4 overflow-hidden whitespace-nowrap text-xs tabular-nums">
        <span className="text-slate-400 font-medium shrink-0">{readoutTime}</span>
        <span className="shrink-0">开 <span className="text-white">{fmtN(readoutOpen)}</span></span>
        <span className="shrink-0">高 <span className="text-red-400">{fmtN(readoutHigh)}</span></span>
        <span className="shrink-0">低 <span className="text-green-400">{fmtN(readoutLow)}</span></span>
        <span className="shrink-0">收 <span className={readoutPct >= 0 ? 'text-red-400' : 'text-green-400'}>{fmtN(readoutClose)}</span></span>
        <span className={`shrink-0 ${readoutPct >= 0 ? 'text-red-400' : 'text-green-400'}`}>{fmtPct(readoutPct)}</span>
      </div>

      {/* Chart area */}
      <div className="rounded-b-lg overflow-hidden border border-slate-800 border-t-0">
        <div ref={mainRef} style={{ height: MAIN_H }} />
        {subPanel && (
          <div className="border-t border-slate-800">
            <div ref={subRef} style={{ height: SUB_H }} />
          </div>
        )}
        {/* 状态带与观察标注是两个独立能力：有状态数据/提示才渲染，避免观察页出现"计算中"占位。 */}
        {(stateSeries || stateHint) && <StateBandOverlay code={code} ktype={ktype} intraday={intraday} series={stateSeries ?? null} hoverDate={hoverDate ?? focusStateKey} hint={stateHint} />}
      </div>

      {/* Floating tooltip：fixed + portal，脱离文档流，永远不参与布局计算。 */}
      {h && createPortal(
        <div
          ref={tooltipRef}
          className="fixed left-0 top-0 z-[60] pointer-events-none bg-slate-800/95 border border-slate-700 rounded-lg px-3 py-2 text-xs shadow-xl"
          style={{ willChange: 'transform' }}
        >
          <div className="font-medium text-slate-300 mb-1">{h.time}</div>
          <div className="grid grid-cols-2 gap-x-4 gap-y-0.5">
            <span className="text-slate-400">开</span><span className="text-white text-right">{fmtN(h.open)}</span>
            <span className="text-slate-400">高</span><span className="text-red-400 text-right">{fmtN(h.high)}</span>
            <span className="text-slate-400">低</span><span className="text-green-400 text-right">{fmtN(h.low)}</span>
            <span className="text-slate-400">收</span><span className={h.pct >= 0 ? 'text-red-400 text-right' : 'text-green-400 text-right'}>{fmtN(h.close)}</span>
            <span className="text-slate-400">涨跌</span><span className={h.pct >= 0 ? 'text-red-400 text-right' : 'text-green-400 text-right'}>{fmtPct(h.pct)}</span>
            <span className="text-slate-400">量</span><span className="text-slate-300 text-right">{(h.volume / 10000).toFixed(1)}万</span>
          </div>
          {mainOverlay === 'MA' && Object.keys(h.ma).length > 0 && (
            <div className="mt-1 pt-1 border-t border-slate-700 grid grid-cols-3 gap-x-3 gap-y-0.5">
              {Object.entries(h.ma).map(([p, v]) => (
                <span key={p} className="text-slate-400">MA{p} <span className="text-slate-200">{fmtN(v)}</span></span>
              ))}
            </div>
          )}
          {mainOverlay === 'BOLL' && h.boll && (
            <div className="mt-1 pt-1 border-t border-slate-700 grid grid-cols-3 gap-x-3 gap-y-0.5">
              <span className="text-slate-400">上轨 <span className="text-red-400">{fmtN(h.boll.upper)}</span></span>
              <span className="text-slate-400">中轨 <span className="text-yellow-400">{fmtN(h.boll.middle)}</span></span>
              <span className="text-slate-400">下轨 <span className="text-green-400">{fmtN(h.boll.lower)}</span></span>
            </div>
          )}
          {subPanel === 'MACD' && h.macd && (
            <div className="mt-1 pt-1 border-t border-slate-700 grid grid-cols-3 gap-x-3 gap-y-0.5">
              <span className="text-slate-400">DIF <span className="text-yellow-400">{fmtN(h.macd.dif)}</span></span>
              <span className="text-slate-400">DEA <span className="text-blue-400">{fmtN(h.macd.dea)}</span></span>
              <span className="text-slate-400">HIST <span className={h.macd.hist >= 0 ? 'text-red-400' : 'text-green-400'}>{fmtN(h.macd.hist)}</span></span>
            </div>
          )}
          {subPanel === 'KDJ' && h.kdj && (
            <div className="mt-1 pt-1 border-t border-slate-700 grid grid-cols-3 gap-x-3 gap-y-0.5">
              <span className="text-slate-400">K <span className="text-yellow-400">{fmtN(h.kdj.k, 1)}</span></span>
              <span className="text-slate-400">D <span className="text-blue-400">{fmtN(h.kdj.d, 1)}</span></span>
              <span className="text-slate-400">J <span className={h.kdj.j > 100 ? 'text-red-400' : h.kdj.j < 0 ? 'text-green-400' : 'text-white'}>{fmtN(h.kdj.j, 1)}</span></span>
            </div>
          )}
          {subPanel === 'RSI' && h.rsi && Object.keys(h.rsi).length > 0 && (
            <div className="mt-1 pt-1 border-t border-slate-700 grid grid-cols-3 gap-x-3 gap-y-0.5">
              {Object.entries(h.rsi).map(([p, v]) => (
                <span key={p} className="text-slate-400">RSI{p} <span className={v > 80 ? 'text-red-400' : v < 20 ? 'text-green-400' : 'text-slate-200'}>{fmtN(v, 1)}</span></span>
              ))}
            </div>
          )}
        </div>,
        document.body,
      )}
    </div>
  );
}
