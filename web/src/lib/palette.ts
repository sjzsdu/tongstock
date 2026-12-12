// A股行情色板（唯一语义来源）：涨红 / 跌绿，与国内行情软件通行语义一致。
// 全站价格涨跌相关的颜色必须引用这里，禁止在组件里散落硬编码色值；
// CSS 侧通过 main.tsx 注入的 --price-up / --price-down 变量引用同一来源。
export const PRICE_PALETTE = {
  up: '#ef4444',
  down: '#22c55e',
  // 平盘 / 中性
  flat: '#cbd5e1',
  // 分时均价线（黄）
  avg: '#facc15',
  // 昨收虚线（橙）
  prevClose: '#f59e0b',
} as const;

// 动作色（ADR-0001 层 2）：「系统建议你做什么」，与涨跌无关。
// 买入蓝实心 / 观察橙描边 / 回避灰描边 / 数据不足灰虚线 / 名额已满降级橙描边。
// 禁止借用 PRICE_PALETTE.up 表达买入或卖出。
// buy 用 #0958d9 而非 antd 默认 #1677ff：实心标签白字在后者上只有 4.10:1，
// 低于 WCAG AA 4.5:1；#0958d9 约 6.16:1（见 semanticColor.test.ts）。
export const ACTION_COLOR = {
  buy: '#0958d9',
  watch: '#f59e0b',
  avoid: '#94a3b8',
  insufficient: '#64748b',
  downgrade: '#f59e0b',
} as const;

// 状态色（ADR-0001 层 3）：系统 / 数据健康，不与钱相关。
// 与主题 token 一致（colorSuccess / colorWarning / colorError）。
// info 是 primary 蓝的唯一来源：图标、聚焦描边、进度条等「信息性蓝」引用它，
// 与层 2 的买入蓝（实心标签）区分开，避免组件里再散落 #1677ff 字面量。
export const STATUS_COLOR = {
  ok: '#22c55e',
  attention: '#f59e0b',
  blocked: '#ef4444',
  neutral: '#94a3b8',
  info: '#1677ff',
} as const;

// 信息类「文字」专用色：实心蓝 #1677ff 在深色卡片底上只有 4.32:1，
// 达不到小字 AA。透明底的 .status-tag-info 改用 antd dark 的 blue7，
// 在 #111827 上约 5.0:1；#1677ff 继续只作实心底（菜单选中、头像等）。
export const STATUS_TEXT_COLOR = {
  info: '#3c89e8',
} as const;

/** 按涨跌值取价格语义色：>0 红、<0 绿、0 平盘灰 */
export function priceColor(value: number): string {
  if (value > 0) return PRICE_PALETTE.up;
  if (value < 0) return PRICE_PALETTE.down;
  return PRICE_PALETTE.flat;
}

/** hex → rgba，用于量柱等需要透明度的场景 */
export function withAlpha(hex: string, alpha: number): string {
  const v = hex.replace('#', '');
  const r = parseInt(v.slice(0, 2), 16);
  const g = parseInt(v.slice(2, 4), 16);
  const b = parseInt(v.slice(4, 6), 16);
  return `rgba(${r},${g},${b},${alpha})`;
}
