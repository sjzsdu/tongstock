/* 效果图渲染器：一套模板覆盖 4 个关键页面 × 默认/空/错误/无权限/加载。
   只读 mock.js，不含任何业务逻辑。 */

(function () {
  const M = window.MOCK;
  const screen = document.body.dataset.screen;
  const STATES = [
    { key: 'ready', label: '默认' },
    { key: 'empty', label: '空' },
    { key: 'error', label: '错误' },
    { key: 'unauthorized', label: '无权限' },
    { key: 'loading', label: '加载' },
  ];
  const ACTIVE_KEY = { dashboard: 'dashboard', selection: 'methods', portfolio: 'portfolio', detail: 'stock' };

  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
  const tagClass = { buy: 'buy', watch: 'watch', avoid: 'avoid', insufficient: 'insufficient', downgrade: 'downgrade' };

  function currentState() {
    const h = (location.hash || '').replace('#', '');
    return STATES.some((s) => s.key === h) ? h : 'ready';
  }

  /* ---------------- 外壳 ---------------- */
  function shell(inner) {
    const active = ACTIVE_KEY[screen];
    const nav = M.nav.map((group) => `
      <div class="nav-group">
        <div class="nav-group-label">${esc(group.group)}</div>
        ${group.items.map((item) => `
          <div class="nav-item ${item.key === active ? 'active' : ''}">
            <span class="dot"></span><span>${esc(item.label)}</span>
          </div>`).join('')}
      </div>`).join('');

    const crumb = {
      dashboard: ['今日决策'],
      selection: ['我的选股方法', '今日候选股票'],
      portfolio: ['持仓卖出'],
      detail: ['个股分析', '贵州茅台'],
    }[screen];

    return `
      <div class="app">
        <aside class="sider">
          <div class="brand">
            <div class="brand-mark">T</div>
            <div>
              <div class="brand-name">TongStock</div>
              <div class="brand-sub">AI 投资决策</div>
            </div>
          </div>
          <nav class="nav">${nav}</nav>
        </aside>
        <div class="main">
          <header class="header">
            <div class="crumb">
              <span>TongStock</span>
              ${crumb.map((c, i) => `<span>/</span>${i === crumb.length - 1 ? `<b>${esc(c)}</b>` : `<span>${esc(c)}</span>`}`).join('')}
            </div>
            <div class="search">输入代码、名称或拼音...</div>
          </header>
          <main class="content"><div class="stack">${inner}</div></main>
        </div>
      </div>`;
  }

  /* ---------------- 通用块 ---------------- */
  function hero() {
    return `
      <section class="hero">
        <span class="tag solid">AI 原生投资决策</span>
        <h1>今天买什么，持仓什么时候卖</h1>
        <p>AI 负责研究与解释；所有分数、行情和证据来自确定性引擎。数据不足时系统会明确拒绝推荐。</p>
        <div class="hero-search">
          <div class="field">输入股票代码、方法名称，或自然语言问题</div>
          <button class="btn primary lg">开始研究</button>
        </div>
        <div class="row" style="margin-top:10px">
          <span class="tiny dim">输入 6 位代码会直接打开个股详情；其余内容交给 AI 研究。</span>
        </div>
      </section>`;
  }

  function summary(cells) {
    return `<section class="summary">${cells.map((c) => `
      <div class="summary-cell">
        <div class="summary-label">${esc(c.label)}</div>
        <div class="summary-value num">${esc(c.value)}</div>
        <div class="summary-note">${esc(c.note)}</div>
      </div>`).join('')}</section>`;
  }

  function alertBlock({ tone = 'info', title, desc, action }) {
    return `<div class="alert ${tone === 'info' ? '' : tone}">
      <div class="bar"></div>
      <div style="flex:1">
        <div class="alert-title">${esc(title)}</div>
        ${desc ? `<div class="alert-desc">${esc(desc)}</div>` : ''}
      </div>
      ${action ? `<div class="alert-action">${action}</div>` : ''}
    </div>`;
  }

  function emptyBlock({ icon = '○', title, message, actions = [] }) {
    return `<div class="empty">
      <div class="empty-icon">${icon}</div>
      <h3>${esc(title)}</h3>
      ${message ? `<p>${esc(message)}</p>` : ''}
      ${actions.length ? `<div class="row" style="margin-top:6px">${actions.map((a) =>
        `<button class="btn ${a.primary ? 'primary' : ''}">${esc(a.label)}</button>`).join('')}</div>` : ''}
    </div>`;
  }

  function skeletonDashboard() {
    return `
      ${summary([{ label: '今日买入候选', value: '—', note: '加载中' }, { label: '需处理持仓', value: '—', note: '加载中' }, { label: '数据日期', value: '—', note: '加载中' }])}
      <div class="card card-pad stack">
        <div class="sk" style="width:180px;height:20px"></div>
        <div class="sk" style="width:100%;height:64px"></div>
        <div class="sk" style="width:100%;height:64px"></div>
        <div class="sk" style="width:70%;height:64px"></div>
      </div>`;
  }

  /* ---------------- 今日决策 ---------------- */
  function dashboard(state) {
    const d = M.dashboard[state] || {};
    if (state === 'loading') return hero() + skeletonDashboard();

    if (state === 'error' || state === 'unauthorized') {
      return hero() + `
        <div class="card card-pad">
          ${state === 'error'
            ? emptyBlock({ icon: '!', title: d.title, message: d.message,
                actions: [{ label: '重试', primary: true }, { label: '查看服务状态', primary: false }] })
            : unauthorizedBlock('dashboard')}
          ${state === 'error' ? `<div class="note" style="margin-top:12px">技术信息：${esc(d.detail)}</div>` : ''}
        </div>`;
    }

    const candidates = d.candidates || [];
    return `
      ${hero()}
      ${summary(d.summary)}
      ${state === 'empty' ? `
        <div class="card card-pad" style="border-left:3px solid var(--warning)">
          <div class="row" style="align-items:flex-start">
            <div style="flex:1">
              <div class="alert-title" style="font-size:15px">${esc(d.empty.title)}</div>
              <p class="muted small" style="margin-top:4px">${esc(d.empty.message)}</p>
              <div class="row" style="margin-top:12px">
                ${d.empty.actions.map((a) => `<button class="btn ${a.primary ? 'primary' : ''}">${esc(a.label)}</button>`).join('')}
              </div>
            </div>
          </div>
        </div>` : `
        <div class="card">
          <div class="card-head">
            <h2>今日候选 · ${esc(M.meta.dataDate)}</h2>
            <div class="row">
              <span class="tag neutral">快照 ${esc(M.meta.snapshot)}</span>
              <span class="tiny dim">扫描 5,214 只 · 通过资格方法 4 个</span>
              <button class="btn">全市场同步</button>
            </div>
          </div>
          ${candidates.map((c) => `
            <div style="display:flex;gap:14px;padding:14px 20px;border-bottom:1px solid var(--border)">
              <div style="width:22px;color:var(--text-3);font-size:12px" class="num">${c.rank}</div>
              <div style="flex:1;min-width:0">
                <div class="row">
                  <b>${esc(c.name)}</b>
                  <span class="code muted small">${esc(c.code)}</span>
                  <span class="tag ${tagClass[c.action]}">${esc(c.actionLabel)}</span>
                  <span class="tiny dim">${esc(c.method)}</span>
                </div>
                <p class="small muted" style="margin-top:4px">${esc(c.explain)}</p>
              </div>
              <div style="text-align:right;flex:none">
                <div class="num" style="font-size:18px;font-weight:600">${c.score}</div>
                <div class="tiny dim">评分</div>
              </div>
            </div>`).join('')}
        </div>`}

      <div class="card">
        <div class="card-head">
          <h2>持仓卖出判断</h2>
          <div class="row">
            ${(d.positions || []).length ? `<span class="tag blocked">${d.positions.length} 个需处理</span>` : ''}
            <button class="btn">查看持仓</button>
          </div>
        </div>
        ${(d.positions || []).length ? d.positions.map((p) => `
          <div style="padding:14px 20px;border-bottom:1px solid var(--border)">
            <div class="row">
              <b>${esc(p.name)}</b><span class="code muted small">${esc(p.code)}</span>
              <span class="tag ${p.action === 'exit' ? 'blocked' : 'attention'}">${esc(p.actionLabel)}</span>
            </div>
            <p class="small muted" style="margin-top:4px">${esc(p.reason)}；最迟 ${esc(p.deadline)}</p>
          </div>`).join('') : `<div class="card-pad small muted">当前没有真实持仓</div>`}
      </div>

      <div class="card card-pad">
        <div class="spread" style="margin-bottom:12px">
          <h2>本次运行日志</h2>
          <span class="tiny dim">数据日期 ${esc(M.meta.dataDate)}</span>
        </div>
        <div class="row" style="gap:32px">
          ${(d.workLog || []).map((l) => `
            <div>
              <div class="small muted">${esc(l.label)}</div>
              <div class="num" style="font-size:20px;font-weight:600">${esc(l.value)}</div>
            </div>`).join('')}
        </div>
      </div>

      <div class="card card-pad">
        <div class="spread">
          <div class="row">
            <span style="color:${d.health.overall === 'ok' ? 'var(--success)' : 'var(--warning)'}">●</span>
            <b>系统状态</b>
            <span class="small muted">${esc(d.health.overallLabel)}</span>
          </div>
          <div class="row" style="gap:20px">
            ${d.health.signals.map((s) => `<span class="small muted">${esc(s.label)} <b style="color:var(--text)">${esc(s.value)}</b></span>`).join('')}
          </div>
        </div>
      </div>

      <div class="note"><b>效果图说明：</b>候选区在摘要条之后、系统状态与运行日志之前。当前实现中该顺序相反，见评审 R-04。</div>`;
  }

  /* ---------------- 今日候选股票 ---------------- */
  function selection(state) {
    const d = M.selection[state] || {};
    if (state === 'loading') {
      return `<div class="card card-pad stack">
        <div class="sk" style="width:220px;height:22px"></div>
        <div class="sk" style="width:100%;height:72px"></div>
        <div class="sk" style="width:100%;height:240px"></div></div>`;
    }
    if (state === 'error' || state === 'unauthorized') {
      return `<div class="card card-pad">
        ${state === 'error'
          ? emptyBlock({ icon: '!', title: d.title, message: d.message,
              actions: [{ label: '重试', primary: true }, { label: '返回我的选股方法', primary: false }] }) +
            `<div class="note" style="margin-top:12px">${esc(d.code)}</div>`
          : unauthorizedBlock('selection')}
      </div>`;
    }

    const head = `
      <div class="spread">
        <div class="row" style="gap:14px">
          <h1>${esc(d.title)}</h1>
          <span class="small muted">快照 ${esc(M.meta.snapshot)} · ${esc(M.meta.dataDate)}</span>
        </div>
        ${state === 'ready' ? `<div class="row">
          <span class="tag neutral">按方法分组</span>
          <span class="tag neutral" style="opacity:.6">平铺列表</span>
          <button class="btn">整批加入自选</button>
        </div>` : ''}
      </div>`;

    const stats = `<div class="card card-pad"><div class="row" style="gap:40px">
      ${d.stats.map((s) => `<div>
        <div class="small muted">${esc(s.label)}</div>
        <div class="num" style="font-size:20px;font-weight:600">${esc(s.value)}</div>
      </div>`).join('')}
    </div></div>
    <details class="details"><summary>运行详情</summary><div class="body">
      ${(d.runDetails || []).map((r) => `<div>
        <div class="tiny dim">${esc(r.label)}</div>
        <div class="num small">${esc(r.value)}</div>
      </div>`).join('')}
    </div></details>`;

    const exclusions = `<div class="card">
      <div class="card-head"><h2>未入选记录（${d.exclusions.reduce((n, e) => n + e.count, 0)}）</h2></div>
      ${d.exclusions.map((e) => `<div style="padding:12px 20px;border-bottom:1px solid var(--border)">
        <div class="row"><b class="small">${esc(e.reason)}</b><span class="tag neutral">${e.count} 条</span></div>
        <p class="tiny dim" style="margin-top:4px">${esc(e.sample)}</p>
      </div>`).join('')}
    </div>`;

    if (state === 'empty') {
      return `${head}${stats}
        ${alertBlock({ tone: 'warning', title: d.blocked.label, desc: d.blocked.detail })}
        <div class="card card-pad">
          ${emptyBlock({ icon: '○', title: '当前没有候选股票 —— 这是合法结果，不是加载失败',
            message: '「没有方法通过门槛」或「通过了门槛但今天没触发」都会得到空榜。平台不会为了凑数量放宽门槛，也不是系统故障。',
            actions: [{ label: '查看未入选记录', primary: true }] })}
        </div>
        ${exclusions}
        <div class="note"><b>效果图说明：</b>空榜同时给出「直接拦截原因」和「合法结果」两层解释，避免被误读为故障。</div>`;
    }

    return `${head}${stats}
      ${alertBlock({ tone: 'info', title: `按方法分组：每个方法本次最多 2 只买入候选 · 共 ${d.groups.reduce((n, g) => n + g.kept.length, 0)} 只、来自 ${d.groups.length} 个方法` })}
      ${d.groups.map((g) => `
        <div class="card">
          <div class="card-head">
            <div class="row">
              <h2>${esc(g.name)}</h2>
              <span class="tag buy">买入 ${g.buy} / 上限 ${g.cap}</span>
              ${g.downgraded ? `<span class="tag downgrade">名额已满降级 ${g.downgraded}</span>` : ''}
            </div>
          </div>
          <div class="table-wrap">
            <table class="table">
              <thead><tr>
                <th style="width:52px">#</th><th style="width:96px">代码</th><th style="width:78px">名称</th>
                <th style="width:150px">动作</th><th style="width:56px">评分</th><th>解释</th><th style="width:96px">操作</th>
              </tr></thead>
              <tbody>
                ${g.rows.map((r) => `<tr>
                  <td class="num muted">${r.rank}</td>
                  <td class="code">${esc(r.code)}</td>
                  <td>${esc(r.name)}</td>
                  <td><span class="tag ${tagClass[r.action]}">${esc(r.actionLabel)}</span></td>
                  <td class="num">${r.score}</td>
                  <td class="explain">${esc(r.explain)}</td>
                  <td><button class="btn link">加入自选</button></td>
                </tr>`).join('')}
              </tbody>
            </table>
          </div>
        </div>`).join('')}
      ${exclusions}
      <div class="note"><b>效果图说明：</b>解释列限制在两行内并附 Tooltip（当前实现无宽度上限，见 R-19）；「名额已满降级」与真观察使用不同 Tag。</div>`;
  }

  /* ---------------- 持仓卖出 ---------------- */
  function portfolio(state) {
    const d = M.portfolio[state] || {};
    const head = `<div class="spread">
      <div>
        <h1>持仓卖出判断</h1>
        <p class="small muted" style="margin-top:4px">基于冻结真实行情和原始方法规则，回答继续持有、减仓还是退出。最终交易由你确认。</p>
      </div>
      <button class="btn">查看今日选股</button>
    </div>`;

    if (state === 'loading') {
      return head + `<div class="card card-pad stack">
        <div class="sk" style="width:100%;height:80px"></div>
        <div class="pos-grid">
          <div class="sk" style="height:220px"></div>
          <div class="sk" style="height:220px"></div>
        </div></div>`;
    }
    if (state === 'error' || state === 'unauthorized') {
      return head + `<div class="card card-pad">
        ${state === 'error'
          ? emptyBlock({ icon: '!', title: d.title, message: d.message,
              actions: [{ label: '重试', primary: true }, { label: '检查服务状态', primary: false }] }) +
            `<div class="note" style="margin-top:12px">${esc(d.detail)}</div>`
          : unauthorizedBlock('portfolio')}
        <div class="note" style="margin-top:12px"><b>关键差异：</b>接口失败不再渲染成「暂无持仓」，否则用户会误判为空仓。见评审 R-03。</div>
      </div>`;
    }
    if (state === 'empty') {
      return head + `<div class="card card-pad">
        ${emptyBlock({ icon: '○', title: '暂无持仓', message: '当前没有真实持仓记录。可以先看今日候选，或检查是否已导入历史成交。',
          actions: [{ label: '查看今日选股', primary: true }, { label: '导入成交', primary: false }] })}
      </div>`;
    }

    return `${head}
      <div class="summary">${d.stats.map((s) => `
        <div class="summary-cell">
          <div class="summary-label">${esc(s.label)}</div>
          <div class="summary-value num ${s.tone === 'up' ? 'up' : s.tone === 'down' ? 'down' : ''}">${esc(s.value)}</div>
          <div class="summary-note">${esc(s.note || '')}</div>
        </div>`).join('')}</div>

      <div class="card">
        <div class="card-head"><h2>AI 风险处置队列</h2><span class="tiny dim">按退出 &gt; 减仓 &gt; 持有排序</span></div>
        ${d.queue.map((q) => `
          <div style="padding:14px 20px;border-bottom:1px solid var(--border)">
            <div class="row">
              <b>${esc(q.name)}</b><span class="code muted small">${esc(q.code)}</span>
              <span class="tag ${q.tone}">${esc(q.actionLabel)}</span>
              ${q.inferred ? '<span class="tag neutral">推断依据</span>' : ''}
            </div>
            <p class="small muted" style="margin-top:4px">${esc(q.reason)}；最迟 ${esc(q.deadline)}</p>
          </div>`).join('')}
      </div>

      <div class="pos-grid">
        ${d.positions.map((p) => `
          <div class="card pos-card">
            <div class="pos-head">
              <div style="min-width:0">
                <div class="pos-name">${esc(p.name)}</div>
                <div class="code tiny dim">${esc(p.code)}</div>
              </div>
              ${p.hasQuote ? `<span class="tag" style="border-color:var(--border-2);color:${p.pnl >= 0 ? 'var(--up)' : 'var(--down)'}">
                ${p.pnl >= 0 ? '+' : ''}${p.pnlPct.toFixed(2)}%
              </span>` : '<span class="tag neutral">无行情</span>'}
            </div>
            <div class="pos-line"><span class="k">买入成本</span><span class="v">¥${p.cost.toFixed(2)}</span></div>
            <div class="pos-line"><span class="k">当前价格</span><span class="v">${p.hasQuote ? '¥' + p.price.toFixed(2) : '<span class="dim">无实时行情</span>'}</span></div>
            <div class="pos-line"><span class="k">持仓数量</span><span class="v">${p.qty} 股</span></div>
            <div class="pos-line"><span class="k">盈亏金额</span><span class="v" style="color:${p.pnl >= 0 ? 'var(--up)' : 'var(--down)'}">${p.hasQuote ? `${p.pnl >= 0 ? '+' : ''}¥${p.pnl.toFixed(2)}` : '<span class="dim">—</span>'}</span></div>
            <div class="tiny dim" style="margin-top:8px">${esc(p.signal)}</div>
            <div class="pos-foot">
              <button class="btn danger">卖出</button>
              <button class="btn">查看个股</button>
            </div>
          </div>`).join('')}
      </div>

      ${alertBlock({ tone: 'info', title: '交易风险提示', desc: '本页面为模拟交易，不涉及真实资金；所有记录仅供学习与回测分析。' })}
      <div class="note"><b>效果图说明：</b>卡片改为自适应栅格且最小 280px（当前固定 360px，375 宽设备溢出，见 R-07）；卖出按钮带二次确认（R-01）；成本按数量加权（R-02）。</div>`;
  }

  /* ---------------- 个股详情 ---------------- */
  function detail(state) {
    const d = M.detail[state] || {};

    if (state === 'loading') {
      return `<div class="card card-pad stack">
        <div class="sk" style="width:260px;height:36px"></div>
        <div class="sk" style="width:100%;height:80px"></div>
        <div class="sk" style="width:100%;height:300px"></div></div>`;
    }
    if (state === 'error' || state === 'unauthorized') {
      return `<div class="card card-pad">
        ${state === 'error'
          ? emptyBlock({ icon: '!', title: d.title, message: d.message,
              actions: [{ label: '重试', primary: true }, { label: '返回个股分析', primary: false }] }) +
            `<div class="note" style="margin-top:12px">${esc(d.detail)}</div>`
          : unauthorizedBlock('detail')}
      </div>`;
    }
    if (state === 'empty') {
      return `<div class="card card-pad">
        ${emptyBlock({ icon: '○', title: d.title, message: d.message,
          actions: [{ label: '重新搜索', primary: true }, { label: '返回首页', primary: false }] })}
      </div>`;
    }

    return `
      <div class="card card-pad">
        <div class="detail-head">
          <div style="flex:1;min-width:0">
            <div class="row">
              <h1>${esc(d.name)}</h1>
              <span class="code muted">${esc(d.code)}</span>
              <span class="tag ok">数据新鲜</span>
            </div>
            <div class="row" style="margin-top:4px">
              <span class="tiny dim">本地日线 2026-12-09 · 已同步 14:30</span>
            </div>
          </div>
          <div style="text-align:right">
            <div class="price up">${d.price.toFixed(2)}</div>
            <div class="num up small">+${d.change.toFixed(2)}　+${d.changePct.toFixed(2)}%</div>
          </div>
        </div>
      </div>

      <div class="card card-pad"><div class="row" style="gap:36px">
        ${d.stats.map((s) => `<div>
          <div class="tiny dim">${esc(s.label)}</div>
          <div class="num" style="font-size:15px;font-weight:600">${esc(s.value)}</div>
        </div>`).join('')}
      </div></div>

      <div class="card">
        <div class="tabs" style="padding:0 12px">
          ${d.tabs.map((t, i) => `<div class="tab ${i === 0 ? 'active' : ''}">${esc(t)}</div>`).join('')}
        </div>
        <div style="padding:16px">
          <div class="chart">
            <div class="candles">${candles()}</div>
            <div class="vol">${volumes()}</div>
          </div>
        </div>
      </div>

      <div class="card card-pad">
        <div class="spread"><b class="small">数据质量诊断</b><span class="tiny dim">默认收起</span></div>
      </div>
      <div class="note"><b>效果图说明：</b>8 个标签在窄屏下有渐隐遮罩提示可横向滚动（当前无指示，见 R-25）。</div>`;
  }

  /* 确定性伪随机，保证每次打开图形一致 */
  function rand(seed) {
    const x = Math.sin(seed * 12.9898) * 43758.5453;
    return x - Math.floor(x);
  }
  function candles() {
    let out = '';
    for (let i = 0; i < 46; i++) {
      const o = 0.3 + rand(i + 1) * 0.55;
      const c = Math.max(0.12, Math.min(0.92, o + (rand(i + 7) - 0.48) * 0.22));
      const hi = Math.min(0.97, Math.max(o, c) + rand(i + 3) * 0.08);
      const lo = Math.max(0.05, Math.min(o, c) - rand(i + 5) * 0.08);
      const up = c >= o;
      out += `<div class="candle" style="height:100%;color:${up ? 'var(--up)' : 'var(--down)'}">
        <i style="top:${(1 - hi) * 100}%;bottom:${lo * 100}%"></i>
        <b style="top:${(1 - Math.max(o, c)) * 100}%;height:${Math.abs(c - o) * 100}%"></b>
      </div>`;
    }
    return out;
  }
  function volumes() {
    let out = '';
    for (let i = 0; i < 46; i++) out += `<span style="height:${8 + rand(i + 11) * 20}px"></span>`;
    return out;
  }

  /* ---------------- 401 统一块 ---------------- */
  function unauthorizedBlock(kind) {
    const d = M[kind].unauthorized;
    return `<div class="empty" style="align-items:stretch;text-align:left">
      <div class="row"><span class="tag blocked">401 未授权</span></div>
      <h3 style="margin-top:6px">${esc(d.title)}</h3>
      <p style="max-width:none">${esc(d.message)}</p>
      <div class="row" style="margin-top:10px">
        <div class="field" style="flex:1;height:36px;display:flex;align-items:center;padding:0 12px;border:1px solid var(--border-2);border-radius:8px;background:var(--surface-2);color:var(--text-3);font-size:13px">粘贴 Access Token</div>
        <button class="btn primary">保存并重试</button>
      </div>
      <div class="tiny dim" style="margin-top:8px">${esc(d.hint)}</div>
    </div>`;
  }

  /* ---------------- 状态切换 ---------------- */
  function switcher(state) {
    return `<div class="switcher">
      ${STATES.map((s) => `<button data-state="${s.key}" class="${s.key === state ? 'on' : ''}">${s.label}</button>`).join('')}
      <span class="sep"></span>
      <button data-narrow="1">窄屏 375</button>
      <a href="index.html">索引</a>
    </div>`;
  }

  function render() {
    const state = currentState();
    const map = { dashboard, selection, portfolio, detail };
    const inner = map[screen](state);
    document.getElementById('root').innerHTML = shell(inner) + switcher(state);

    document.querySelectorAll('.switcher [data-state]').forEach((btn) => {
      btn.addEventListener('click', () => { location.hash = btn.dataset.state; });
    });
    document.querySelector('[data-narrow]').addEventListener('click', () => {
      document.body.classList.toggle('narrow');
    });
  }

  window.addEventListener('hashchange', render);
  if (location.search.indexOf('narrow') >= 0) document.body.classList.add('narrow');
  render();
})();
