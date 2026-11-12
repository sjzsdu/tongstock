/**
 * 热点事件的展示层格式化。
 *
 * 后端的事件标题是「簇内前两个关键词拼接」（英文 token，如 `ai gpu`），
 * 关键词本身是聚类用的 token 而不是给人读的文案。这里只做**不改语义**的排版：
 * 已知缩写统一大写、普通英文词首字母大写、用「·」分隔；中文标题原样返回。
 * 真正的事件标题需要后端给代表新闻标题，那是数据层的事，不在前端臆造。
 */

/** 财经语境里高频的缩写，统一大写才像专业榜单 */
const ACRONYMS = new Map<string, string>([
  ['ai', 'AI'],
  ['aigc', 'AIGC'],
  ['gpu', 'GPU'],
  ['cpu', 'CPU'],
  ['hbm', 'HBM'],
  ['llm', 'LLM'],
  ['agi', 'AGI'],
  ['etf', 'ETF'],
  ['fof', 'FOF'],
  ['ipo', 'IPO'],
  ['mbo', 'MBO'],
  ['ceo', 'CEO'],
  ['cfo', 'CFO'],
  ['cpi', 'CPI'],
  ['ppi', 'PPI'],
  ['gdp', 'GDP'],
  ['pmi', 'PMI'],
  ['opec', 'OPEC'],
  ['oecd', 'OECD'],
  ['apec', 'APEC'],
  ['wto', 'WTO'],
  ['imf', 'IMF'],
  ['sec', 'SEC'],
  ['fed', 'FED'],
  ['ecb', 'ECB'],
  ['api', 'API'],
  ['cuda', 'CUDA'],
  ['idc', 'IDC'],
  ['aidc', 'AIDC'],
  ['ocs', 'OCS'],
  ['vlcc', 'VLCC'],
  ['ev', 'EV'],
  ['ip', 'IP'],
  ['rv', 'RV'],
  ['sdk', 'SDK'],
  ['nft', 'NFT'],
]);

const CJK = /[\u4e00-\u9fff]/;

function formatToken(token: string): string {
  const upper = ACRONYMS.get(token.toLowerCase());
  if (upper) return upper;
  // 纯英文小写词：首字母大写（coreweave → Coreweave、rundown → Rundown）
  if (/^[a-z][a-z0-9.&+-]*$/.test(token)) {
    return token.charAt(0).toUpperCase() + token.slice(1);
  }
  return token;
}

/**
 * 事件标题的可读化排版。中文标题原样返回；英文关键词拼接按「·」分段。
 * 单 token 或空标题不会额外加分隔符。
 */
export function formatEventTitle(title: string | undefined | null): string {
  const raw = (title ?? '').trim().replace(/\s+/g, ' ');
  if (!raw) return '未命名事件';
  if (CJK.test(raw)) return raw;
  const tokens = raw.split(' ').filter(Boolean);
  if (tokens.length === 0) return '未命名事件';
  return tokens.map(formatToken).join(' · ');
}

/**
 * 来源分布摘要：只列提及最多的前 N 家，形如「财联社 36 · 东方财富 19」。
 * 榜单行里放来源比放关键词 tag 有用得多——用户能一眼看出这个话题在哪儿发酵。
 */
export function eventSourceSummary(
  sourceCounts: Record<string, number> | undefined | null,
  limit = 2,
): string {
  if (!sourceCounts) return '';
  return Object.entries(sourceCounts)
    .filter(([, count]) => count > 0)
    .sort((a, b) => b[1] - a[1])
    .slice(0, limit)
    .map(([source, count]) => `${source} ${count}`)
    .join(' · ');
}

/** 事件相关的股票数（去重后），用于「12 只相关股」这类元信息 */
export function relatedStockCount(codes: string[] | undefined | null): number {
  if (!codes || codes.length === 0) return 0;
  return new Set(codes).size;
}

/**
 * 相对时间：刚刚 / N 分钟前 / N 小时前 / N 天前 / MM-DD。
 * 资讯榜单的价值就在「多新」，绝不能用绝对时间戳去让人自己算。
 */
export function formatEventAge(updatedAt: string | undefined | null, now = Date.now()): string {
  if (!updatedAt) return '';
  const ts = new Date(updatedAt).getTime();
  if (!Number.isFinite(ts)) return '';
  const minutes = Math.floor((now - ts) / 60000);
  if (minutes < 1) return '刚刚';
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  if (days < 7) return `${days} 天前`;
  const date = new Date(ts);
  const mm = String(date.getMonth() + 1).padStart(2, '0');
  const dd = String(date.getDate()).padStart(2, '0');
  return `${mm}-${dd}`;
}

/**
 * 榜单热度条长度：用「关联资讯条数」而不是 hotIndex。
 * 后端 hotIndex 由条数直接算出并封顶 100，TOP10 里几乎全是 100，
 * 拿它画条等于所有条都一样长；条数是真实的、可比较的。
 */
export function eventHeatPercent(newsCount: number, maxNewsCount: number): number {
  if (!Number.isFinite(newsCount) || !Number.isFinite(maxNewsCount) || maxNewsCount <= 0) return 0;
  const pct = (newsCount / maxNewsCount) * 100;
  return Math.min(100, Math.max(6, Math.round(pct)));
}
