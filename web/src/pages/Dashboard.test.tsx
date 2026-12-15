// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Dashboard from './Dashboard'
import { TongStockAPIError } from '../api/client'

const mocks = vi.hoisted(() => ({
  dashboardToday: vi.fn(),
  positionDecisionToday: vi.fn(),
  stockSearchIndex: vi.fn(),
  codesMarket: vi.fn(),
  syncDaily: vi.fn(),
  onboardingRun: vi.fn(),
  agentChat: vi.fn(),
}))

vi.mock('../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/client')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      dashboardToday: mocks.dashboardToday,
      positionDecisionToday: mocks.positionDecisionToday,
      stockSearchIndex: mocks.stockSearchIndex,
      codesMarket: mocks.codesMarket,
      syncDaily: mocks.syncDaily,
      onboardingRun: mocks.onboardingRun,
      agentChat: mocks.agentChat,
    },
  }
})

// 候选行的解释截断/评分对齐由组件自身保证，这里用桩件让首页布局测试聚焦层级与空态。
vi.mock('../components/dashboard/CandidateExplanation', () => ({
  default: ({ candidates }: { candidates: unknown[] }) => (
    <div data-testid="candidate-list">{candidates.length} 条候选</div>
  ),
}))

const LONG_ANSWER = '这是很长的 AI 研究结论，包含真实数据与证据，并且远超一行摘要的长度，展开后应当能看到完整内容。本结论基于冻结快照中的真实行情与已验证方法的样本外证据，没有通过证据门槛的方法不会被纳入。';

const today = {
  as_of: '2026-12-10',
  data: { snapshot_frozen: true, coverage_pct: 100, ready_codes: 1, expected_codes: 1, fresh: true, detail: '' },
  methods: { total: 0, verified: 0, observing: 0, candidate: 0, rejected: 0, degraded: 0, retired: 0, by_status: {} },
  positions: { holding_count: 0, urgent_actions: 0, has_decision_run: false },
  empty_state: { reason: 'data_not_synced', title: '尚未同步', message: '本地日线尚未同步，请先同步真实行情', actions: [] },
  work_log: { available: false, lines: [] },
  health: { overall: 'ok', signals: [] },
}

const todayWithCandidates = {
  ...today,
  data: { ...today.data, latest_kline_date: '2026-12-10', latest_snapshot_date: '2026-12-10' },
  methods: { ...today.methods, total: 3, verified: 2 },
  positions: { holding_count: 2, urgent_actions: 1, has_decision_run: true },
  selection: {
    run_id: 'run-1',
    snapshot_id: 'snap-1',
    feature_snapshot_id: 'feature-1',
    snapshot_date: '2026-12-10',
    status: 'completed',
    created_at: '2026-12-10',
    scanned_stocks: 100,
    eligible_methods: 2,
    candidate_count: 2,
    buy_count: 1,
    action_counts: {},
    exclusion_counts: {},
    sample_exclusions: [],
    candidates: [
      { code: '600000', rank: 1, score: 0.72, action: 'buy' },
      { code: '000001', rank: 2, score: 0.68, action: 'watch' },
    ],
  },
  empty_state: { reason: 'has_candidates', title: '已有候选', message: '已有候选', actions: [] },
}

function renderPage() {
  return render(
    <MemoryRouter>
      <Dashboard />
    </MemoryRouter>,
  )
}

beforeEach(() => {
  const storage = new Map<string, string>()
  Object.defineProperty(window, 'localStorage', {
    configurable: true,
    value: {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => { storage.set(key, value) },
    },
  })
  const session = new Map<string, string>()
  Object.defineProperty(window, 'sessionStorage', {
    configurable: true,
    value: {
      getItem: (key: string) => session.get(key) ?? null,
      setItem: (key: string, value: string) => { session.set(key, value) },
    },
  })
  const now = new Date()
  const date = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`
  window.sessionStorage.setItem('tongstock.market.sync.date', date)
  window.sessionStorage.setItem('tongstock.market.rebuild.date', date)
  mocks.dashboardToday.mockResolvedValue(today)
  mocks.positionDecisionToday.mockResolvedValue({ decisions: [] })
  mocks.stockSearchIndex.mockResolvedValue({ items: [] })
  mocks.agentChat.mockResolvedValue({ response: LONG_ANSWER })
})

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('Dashboard 统一空态', () => {
  it('无候选时由统一空态占据候选区：后端标题渲染为 h2，不再插入独立空卡片', async () => {
    renderPage()

    expect(await screen.findByRole('heading', { level: 2, name: '尚未同步' })).toBeTruthy()
    expect(screen.queryByText('本次运行没有候选')).toBeNull()
  })
})

describe('Dashboard 降级提示', () => {
  it('部分请求失败时明确提示哪些数据未更新，不静默吞掉', async () => {
    mocks.stockSearchIndex.mockRejectedValue(new Error('index down'))

    renderPage()

    expect(await screen.findByText('部分数据读取失败')).toBeTruthy()
    expect(screen.getByText(/股票名称/)).toBeTruthy()
  })

  it('今日状态 401 显示未授权，不说服务未启动', async () => {
    mocks.dashboardToday.mockRejectedValue(
      new TongStockAPIError('unauthorized', 'unauthorized', undefined, 401),
    )

    renderPage()

    expect(await screen.findByText('未授权')).toBeTruthy()
    expect(screen.queryByText(/请确认服务已启动/)).toBeNull()
  })
})

describe('Dashboard 首屏层级', () => {
  it('决策摘要展示候选数、方法数、需处理持仓数与本地日线，并置于候选之前', async () => {
    mocks.dashboardToday.mockResolvedValue(todayWithCandidates)
    mocks.positionDecisionToday.mockResolvedValue({
      decisions: [{ code: '600000', name: '浦发银行', action: 'exit', explanation: '触发退出', deadline: '2026-12-12', inferred: false }],
    })

    renderPage()

    expect(await screen.findByTestId('summary-candidates')).toBeTruthy()
    expect(screen.getByTestId('summary-candidates').textContent).toBe('2')
    expect(screen.getByTestId('summary-methods').textContent).toBe('2')
    expect(screen.getByTestId('summary-urgent').textContent).toBe('1')
    expect(screen.getByText('2026-12-10')).toBeTruthy()
    expect(screen.getAllByText(/已冻结/).length).toBeGreaterThan(0)
    expect(screen.getByTestId('candidate-list')).toBeTruthy()

    const summary = screen.getByText('决策摘要')
    const candidateList = screen.getByTestId('candidate-list')
    expect(summary.compareDocumentPosition(candidateList) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('无候选时空态替换候选区，不出现候选卡', async () => {
    renderPage()

    expect(await screen.findByText('尚未同步')).toBeTruthy()
    expect(screen.queryByTestId('candidate-list')).toBeNull()
    expect(screen.queryByText(/^今日候选 ·/)).toBeNull()
  })

  it('系统状态默认折叠，展开后才显示面板明细', async () => {
    renderPage()

    const toggle = await screen.findByRole('button', { name: /系统状态/ })
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    fireEvent.click(toggle)
    expect(toggle.getAttribute('aria-expanded')).toBe('true')
  })

  it('首次引导可跳过并写入 localStorage，刷新后不再出现', async () => {
    const first = renderPage()
    fireEvent.click(await screen.findByRole('button', { name: '跳过引导' }))
    expect(window.localStorage.getItem('tongstock.onboarding.done')).toBe('1')
    first.unmount()

    renderPage()
    expect(await screen.findByText('今天买什么，持仓什么时候卖')).toBeTruthy()
    expect(screen.queryByText('第一次使用？跟着走一遍')).toBeNull()
  })
})

describe('Dashboard 搜索双行为', () => {
  it('输入 6 位代码与非代码文本时提示不同，空输入恢复默认占位', () => {
    renderPage()
    const input = screen.getByPlaceholderText('输入股票代码、方法名称，或自然语言问题')

    expect(screen.queryByTestId('search-hint')).toBeNull()
    fireEvent.change(input, { target: { value: '600000' } })
    expect(screen.getByTestId('search-hint').textContent).toBe('按 Enter 打开个股')
    fireEvent.change(input, { target: { value: '怎么选股' } })
    expect(screen.getByTestId('search-hint').textContent).toBe('按 Enter 开始 AI 研究')
    expect(screen.queryByText('按 Enter 打开个股')).toBeNull()
    fireEvent.change(input, { target: { value: '' } })
    expect(screen.queryByTestId('search-hint')).toBeNull()
  })

  it('AI 研究结果默认只显示摘要，展开后才显示全文', async () => {
    renderPage()
    const input = screen.getByPlaceholderText('输入股票代码、方法名称，或自然语言问题')
    fireEvent.change(input, { target: { value: '怎么选股' } })
    fireEvent.click(screen.getByRole('button', { name: /开始研究/ }))

    expect(await screen.findByText('AI 研究结果')).toBeTruthy()
    expect(screen.queryByText(LONG_ANSWER)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: '展开全文' }))
    expect(screen.getByText(LONG_ANSWER)).toBeTruthy()
  })
})

describe('Dashboard 可访问性与术语', () => {
  it('首页恰好一个 h1，且为 Hero 标题', async () => {
    renderPage()

    const headings = await screen.findAllByRole('heading', { level: 1 })
    expect(headings).toHaveLength(1)
    expect(headings[0].textContent).toBe('今天买什么，持仓什么时候卖')
  })

  it('帮助区有术语表入口，展开后六个术语都有解释', async () => {
    renderPage()

    const toggle = await screen.findByRole('button', { name: /帮助：术语表/ })
    fireEvent.click(toggle)
    for (const term of ['快照', '冻结', '验证门槛', '留出验证', '买入名额', '推断依据']) {
      expect(screen.getAllByText(term).length).toBeGreaterThan(0)
    }
  })

  it('六个术语在页面速览中各有一处带 title/aria-label 的 Term', async () => {
    const { container } = renderPage()
    await screen.findByText('决策摘要')

    const terms = Array.from(container.querySelectorAll('.glossary-term'))
    for (const term of ['快照', '冻结', '验证门槛', '留出验证', '买入名额', '推断依据']) {
      const matches = terms.filter((el) => el.textContent === term)
      expect(matches.length, `${term} 至少有一处 Term`).toBeGreaterThan(0)
      for (const el of matches) {
        expect(el.getAttribute('title')).toBeTruthy()
        expect(el.getAttribute('aria-label')).toContain(term)
      }
    }
  })
})

describe('Dashboard 持仓卖出判断标签', () => {
  it('清仓用红描边、减仓用橙描边、其它动作用灰描边，按严重度区分', async () => {
    mocks.dashboardToday.mockResolvedValue(todayWithCandidates)
    mocks.positionDecisionToday.mockResolvedValue({
      decisions: [
        { code: '600000', name: '浦发银行', action: 'exit', explanation: '触发退出', deadline: '2026-12-12', inferred: false, priority: 'high', executable: true, return_pct: -8, price_time: '2026-12-10' },
        { code: '000001', name: '平安银行', action: 'reduce', explanation: '部分止盈', deadline: '2026-12-13', inferred: false, priority: 'medium', executable: true, return_pct: 5, price_time: '2026-12-10' },
        { code: '601398', name: '工商银行', action: 'hold', explanation: '继续持有', deadline: '2026-12-20', inferred: false, priority: 'low', executable: true, return_pct: 1, price_time: '2026-12-10' },
      ],
    })

    renderPage()

    // 动作值显示中文，后端枚举不再直出（颜色仍按严重度区分）
    expect((await screen.findByText('退出')).className).toContain('status-tag-blocked')
    expect(screen.getByText('减仓').className).toContain('status-tag-attention')
    expect(screen.getByText('继续持有').className).toContain('status-tag-neutral')
    expect(screen.queryByText('exit')).toBeNull()
    expect(screen.queryByText('reduce')).toBeNull()
    expect(screen.queryByText('hold')).toBeNull()

  })
})
