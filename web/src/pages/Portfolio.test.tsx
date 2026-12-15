// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Portfolio from './Portfolio'

const mocks = vi.hoisted(() => ({
  tradePositions: vi.fn(),
  positionDecisionToday: vi.fn(),
  quotes: vi.fn(),
  tradeCreate: vi.fn(),
}))

vi.mock('../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/client')>()
  return {
    ...actual,
    api: {
      tradePositions: mocks.tradePositions,
      positionDecisionToday: mocks.positionDecisionToday,
      quotes: mocks.quotes,
      tradeCreate: mocks.tradeCreate,
    },
  }
})

const position = {
  code: '600000',
  name: '浦发银行',
  price: 10,
  signal: 'test-signal',
  reason: 'test-reason',
  ktype: 9,
  created_at: '2026-12-10T00:00:00Z',
}

function renderPage() {
  return render(
    <MemoryRouter>
      <Portfolio />
    </MemoryRouter>,
  )
}

beforeEach(() => {
  mocks.positionDecisionToday.mockResolvedValue({ decisions: [] })
  mocks.quotes.mockResolvedValue([])
  mocks.tradePositions.mockResolvedValue({ positions: [] })
})

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('Portfolio 失败态与未授权态', () => {
  it('持仓读取失败时显示错误与重试，不伪装成空仓', async () => {
    mocks.tradePositions.mockRejectedValue(new Error('服务错误'))

    renderPage()

    expect(await screen.findByText('持仓读取失败')).toBeTruthy()
    expect(screen.getByRole('button', { name: /重试/ })).toBeTruthy()
    expect(screen.queryByText('暂无持仓')).toBeNull()
    expect(screen.queryByText('加载中...')).toBeNull()
  })

  it('决策接口失败时保留持仓列表，只降级风险队列', async () => {
    mocks.tradePositions.mockResolvedValue({ positions: [position] })
    mocks.quotes.mockResolvedValue([{ Code: '600000', Price: 11 }])
    mocks.positionDecisionToday.mockRejectedValue(new Error('decision down'))

    renderPage()

    expect(await screen.findByText('600000')).toBeTruthy()
    expect(screen.getByText(/风险处置队列读取失败/)).toBeTruthy()
    expect(screen.queryByText('AI 风险处置队列')).toBeNull()
    expect(screen.queryByText('暂无持仓')).toBeNull()
  })

  it('风险队列动作值显示中文，不把后端枚举英文直出给用户', async () => {
    mocks.positionDecisionToday.mockResolvedValue({
      decisions: [{
        code: '600000', name: '浦发银行', action: 'exit', priority: 'high',
        deadline: '2026-12-16', inferred: false, executable: false,
        return_pct: -3.2, price_time: '2026-12-15', explanation: '跌破退出线',
      }],
    })

    renderPage()

    expect(await screen.findByText(/600000 浦发银行 · 退出/)).toBeTruthy()
    expect(screen.queryByText(/· exit/)).toBeNull()
  })

  it('加载态使用 PageLoading 的可访问占位，而非裸文字', async () => {
    let resolvePositions: (value: unknown) => void = () => {}
    mocks.tradePositions.mockReturnValue(new Promise((resolve) => { resolvePositions = resolve }))

    renderPage()

    expect(screen.getByRole('status')).toBeTruthy()
    expect(screen.queryByText('加载中...')).toBeNull()
    resolvePositions({ positions: [] })
    expect(await screen.findByText('暂无持仓')).toBeTruthy()
  })
})
