// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react'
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
    },
  }
})

const today = {
  as_of: '2026-12-10',
  data: { snapshot_frozen: true, coverage_pct: 100, ready_codes: 1, expected_codes: 1, fresh: true, detail: '' },
  methods: { total: 0, verified: 0, observing: 0, candidate: 0, rejected: 0, degraded: 0, retired: 0, by_status: {} },
  positions: { holding_count: 0, urgent_actions: 0, has_decision_run: false },
  empty_state: { reason: 'data_not_synced', title: '尚未同步', message: '尚未同步', actions: [] },
  work_log: { available: false, lines: [] },
  health: { overall: 'ok', signals: [] },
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
