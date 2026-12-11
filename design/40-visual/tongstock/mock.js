/* 效果图唯一数据源。全部为 mock，不对应任何真实行情或真实用户。
   替换此文件即可换一套演示数据，页面模板无需改动。 */

window.MOCK = {
  meta: {
    asOf: '2026-12-09 14:32',
    dataDate: '2026-12-09',
    snapshot: 'snap-20261209-4f2a',
    note: '效果图为 30-ui 规范的目标态，非当前线上截图；数据均为 mock。',
  },

  nav: [
    { group: '决策', items: [
      { key: 'dashboard', label: '今日决策' },
      { key: 'observations', label: '走势验证' },
      { key: 'portfolio', label: '持仓卖出' },
    ] },
    { group: '选股方法', items: [
      { key: 'methods', label: '我的选股方法' },
      { key: 'advanced', label: '高级研究与管理' },
      { key: 'agent', label: 'AI 助手' },
    ] },
    { group: '行情工具', items: [
      { key: 'watchlist', label: '自选股' },
      { key: 'stock', label: '个股分析' },
      { key: 'blocks', label: '股票池' },
      { key: 'screen', label: '信号筛选' },
      { key: 'news', label: '财经资讯' },
    ] },
    { group: '系统', items: [{ key: 'settings', label: '配置' }] },
  ],

  dashboard: {
    ready: {
      health: {
        overall: 'attention',
        overallLabel: '需要关注',
        signals: [
          { label: '行情', value: '2026-12-09', status: 'ok' },
          { label: '已验证方法', value: '4 个', status: 'ok' },
          { label: '今日候选', value: '3 只', status: 'attention' },
          { label: '持仓', value: '1 需处理', status: 'attention' },
        ],
      },
      summary: [
        { label: '今日买入候选', value: '3 只', note: '来自 2 个方法' },
        { label: '需处理持仓', value: '1 只', note: '退出 1 · 减仓 0' },
        { label: '数据日期', value: '12-09', note: '本地日线 · 已冻结' },
      ],
      candidates: [
        { rank: 1, code: '600519', name: '贵州茅台', action: 'buy', actionLabel: '买入',
          method: '高股息回踩 20 日线', score: 86, explain: '股息率 3.4%，近 20 日回调 6.2% 触及 20 日均线且未破，成交额较 5 日均值放大 1.3 倍。' },
        { rank: 2, code: '002714', name: '牧原股份', action: 'buy', actionLabel: '买入',
          method: '猪周期拐点', score: 79, explain: '能繁母猪存栏连续 3 个月环比下降，股价站上 60 日线第 4 个交易日。' },
        { rank: 3, code: '300750', name: '宁德时代', action: 'downgrade', actionLabel: '名额已满 · 降级观察',
          method: '高股息回踩 20 日线', score: 77, explain: '已通过买入门槛，因该方法本次 2 个买入名额已满而降级观察，不是股票不达标。' },
      ],
      positions: [
        { code: '000858', name: '五粮液', action: 'exit', actionLabel: '退出',
          reason: '跌破方法止损线 −8%，且方法已在前向跟踪中衰减', deadline: '2026-12-10 收盘前' },
      ],
      workLog: [
        { label: '扫描', value: '5,214', tone: 'neutral' },
        { label: '通过资格方法', value: '4', tone: 'positive' },
        { label: '数据不足', value: '38', tone: 'warning' },
        { label: '条件失效', value: '2', tone: 'neutral' },
        { label: '达标', value: '3', tone: 'positive' },
      ],
    },
    empty: {
      health: {
        overall: 'attention',
        overallLabel: '需要关注',
        signals: [
          { label: '行情', value: '2026-12-09', status: 'ok' },
          { label: '已验证方法', value: '4 个', status: 'ok' },
          { label: '今日候选', value: '0 只', status: 'attention' },
          { label: '持仓', value: '空仓', status: 'neutral' },
        ],
      },
      summary: [
        { label: '今日买入候选', value: '0 只', note: '门槛未放宽' },
        { label: '需处理持仓', value: '0 只', note: '当前空仓' },
        { label: '数据日期', value: '12-09', note: '本地日线 · 已冻结' },
      ],
      empty: {
        reason: 'no_candidates',
        title: '今天没有候选，这是合法结果',
        message: '4 个方法已通过证据门槛并完成扫描，但今天没有股票同时满足入场条件。平台不会为了凑数量放宽门槛。',
        actions: [
          { label: '查看排除原因', primary: true },
          { label: '运行日志', primary: false },
        ],
      },
      workLog: [
        { label: '扫描', value: '5,214', tone: 'neutral' },
        { label: '通过资格方法', value: '4', tone: 'positive' },
        { label: '数据不足', value: '512', tone: 'warning' },
        { label: '条件失效', value: '4,702', tone: 'neutral' },
        { label: '达标', value: '0', tone: 'warning' },
      ],
    },
    error: {
      title: '无法读取今日状态',
      message: '后端没有返回今日状态读模型。可能是服务未启动、Token 失效或接口超时。',
      detail: '请求 GET /api/dashboard/today 失败（超时 30s）',
    },
    unauthorized: {
      title: '需要访问令牌',
      message: '当前是远程访问，接口返回 401。令牌只保存在本机浏览器，不会上传。',
      hint: '令牌在服务端 config.yaml 的 server.token 配置',
    },
    loading: {},
  },

  selection: {
    ready: {
      title: '今日候选股票',
      stats: [
        { label: '买入', value: '2', tone: 'buy' },
        { label: '观察', value: '4', tone: 'watch' },
        { label: '名额已满降级', value: '1', tone: 'warning' },
      ],
      runDetails: [
        { label: '候选总数', value: '14' },
        { label: '扫描股票', value: '5,214' },
        { label: '可用方法', value: '4' },
        { label: '快照', value: 'snap-20261209-4f2a' },
      ],
      groups: [
        {
          name: '高股息回踩 20 日线',
          buy: 1, cap: 2, downgraded: 1,
          rows: [
            { rank: 1, code: '600519', name: '贵州茅台', action: 'buy', actionLabel: '买入', score: 86,
              date: '2026-12-09', method: '高股息回踩 20 日线', explain: '股息率 3.4%，回调至 20 日线未破，成交额放大 1.3 倍。' },
            { rank: 3, code: '300750', name: '宁德时代', action: 'downgrade', actionLabel: '名额已满 · 降级观察', score: 77,
              date: '2026-12-09', method: '高股息回踩 20 日线', explain: '已达买入门槛，因该方法 2 个名额被更靠前候选占满而降级。' },
          ],
        },
        {
          name: '猪周期拐点',
          buy: 1, cap: 2, downgraded: 0,
          rows: [
            { rank: 2, code: '002714', name: '牧原股份', action: 'buy', actionLabel: '买入', score: 79,
              date: '2026-12-09', method: '猪周期拐点', explain: '能繁母猪存栏连续 3 个月环比下降，站上 60 日线第 4 日。' },
          ],
        },
      ],
      exclusions: [
        { reason: '数据不足', count: 7, sample: '600000 · 近 20 日停牌 6 日，样本不完整' },
        { reason: '条件失效', count: 4, sample: '000001 · 跌破 20 日线，入场条件不再成立' },
      ],
    },
    empty: {
      title: '今日候选股票',
      stats: [
        { label: '买入', value: '0', tone: 'buy' },
        { label: '观察', value: '0', tone: 'watch' },
        { label: '名额已满降级', value: '0', tone: 'warning' },
      ],
      runDetails: [
        { label: '候选总数', value: '0' },
        { label: '扫描股票', value: '5,214' },
        { label: '可用方法', value: '4' },
        { label: '快照', value: 'snap-20261209-4f2a' },
      ],
      blocked: {
        label: '本次筛选没有产生候选：数据不足（512 条）',
        detail: '512 只股票在 2026-12-09 缺少完整日线，入场规则从未被执行。这不是「股票不达标」。',
      },
      exclusions: [
        { reason: '数据不足', count: 512, sample: '600000 · 缺少 2026-12-09 日线' },
        { reason: '条件失效', count: 4702, sample: '000001 · 未触及入场区间' },
      ],
    },
    error: {
      title: '读取选股结果失败',
      message: '这次运行的结果暂时读不到，可能是服务重启或运行已被清理。',
      code: 'HTTP 503 · selection run snap-20261209-4f2a',
    },
    unauthorized: {
      title: '无法查看这次选股结果',
      message: '接口返回 401，当前浏览器没有有效的访问令牌。',
      hint: '输入令牌后会自动重试本次请求',
    },
    loading: {},
  },

  portfolio: {
    ready: {
      stats: [
        { label: '持仓数量', value: '3 只', note: '2 只有实时行情', tone: 'neutral' },
        { label: '持仓成本', value: '¥82,480', note: 'Σ 单价 × 数量', tone: 'neutral' },
        { label: '当前市值', value: '¥87,008', note: '无行情按成本计', tone: 'neutral' },
        { label: '总盈亏', value: '+¥4,528', note: '市值 − 成本', tone: 'up' },
        { label: '盈亏比例', value: '+5.49%', note: '总盈亏 ÷ 成本', tone: 'up' },
        { label: '盈利占比', value: '33.3%', note: '1 / 3 只浮盈', tone: 'neutral' },
      ],
      queue: [
        { code: '000858', name: '五粮液', action: 'exit', actionLabel: '退出', tone: 'blocked',
          reason: '跌破方法止损线 −8%，方法在前向跟踪中已衰减', deadline: '2026-12-10 收盘前', inferred: false },
        { code: '600036', name: '招商银行', action: 'reduce', actionLabel: '减仓', tone: 'attention',
          reason: '浮盈 18%，触及分批止盈第一档；建议减 1/2', deadline: '2026-12-11 收盘前', inferred: true },
      ],
      positions: [
        { code: '600036', name: '招商银行', cost: 32.10, price: 37.94, qty: 1200, pnl: 7008, pnlPct: 18.19, signal: '高股息回踩 20 日线', hasQuote: true },
        { code: '000858', name: '五粮液', cost: 148.60, price: 136.20, qty: 200, pnl: -2480, pnlPct: -8.35, signal: '白酒动销拐点', hasQuote: true },
        { code: '601899', name: '紫金矿业', cost: 17.80, price: 18.02, qty: 800, pnl: 0, pnlPct: 0, signal: '无原始方法血缘 · 推断依据', hasQuote: false },
      ],
    },
    empty: {
      stats: [],
      queue: [],
      positions: [],
    },
    error: {
      title: '持仓读取失败',
      message: '无法连接本地服务，持仓与卖出判断都暂不可用。',
      detail: 'GET /api/trade/positions 失败 · 网络错误',
    },
    unauthorized: {
      title: '需要访问令牌才能查看持仓',
      message: '接口返回 401。持仓属于账户数据，不会在未授权时渲染为空仓。',
      hint: '令牌只保存在本机浏览器',
    },
    loading: {},
  },

  detail: {
    ready: {
      code: '600519',
      name: '贵州茅台',
      price: 1523.40,
      change: 18.60,
      changePct: 1.24,
      stats: [
        { label: '开盘', value: '1508.00' },
        { label: '最高', value: '1531.80' },
        { label: '最低', value: '1502.20' },
        { label: '成交量', value: '2.84 万手' },
        { label: '成交额', value: '43.1 亿' },
        { label: '换手', value: '0.23%' },
      ],
      tabs: ['K线+指标', '信号', '对比', '财务', '公司', '分红', '分时', '资讯'],
    },
    empty: {
      code: '000000',
      title: '未找到该股票',
      message: '代码 000000 不在本地股票列表中，请重新搜索。',
    },
    error: {
      code: '600519',
      title: '行情读取失败',
      message: '本地日线库暂时不可读，可能是同步任务正在写入。',
      detail: 'GET /api/stock/600519/quote 超时',
    },
    unauthorized: {
      code: '600519',
      title: '需要访问令牌',
      message: '接口返回 401，无法读取该股票的行情与财务数据。',
      hint: '输入令牌后自动重试',
    },
    loading: {},
  },
};
