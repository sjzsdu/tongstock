// @vitest-environment jsdom
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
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

function LocationProbe() {
  const location = useLocation()
  return <div data-testid="location">{location.pathname}</div>
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/']}>
      <Routes>
        <Route path="/" element={<Portfolio />} />
        <Route path="/stock/:code/chart" element={<LocationProbe />} />
      </Routes>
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
    expect(screen.getByText(/持仓卖出判断读取失败/)).toBeTruthy()
    expect(screen.queryByText('AI 风险处置队列')).toBeNull()
    expect(screen.queryByText('暂无持仓')).toBeNull()
  })

  it('动作值显示中文，不把后端枚举英文直出给用户（判断并入持仓卡片）', async () => {
    mocks.tradePositions.mockResolvedValue({ positions: [position] })
    mocks.quotes.mockResolvedValue([{ Code: '600000', Price: 11 }])
    mocks.positionDecisionToday.mockResolvedValue({
      decisions: [{
        code: '600000', name: '浦发银行', action: 'exit', priority: 'high',
        deadline: '2026-12-16', inferred: false, executable: false,
        return_pct: -3.2, price_time: '2026-12-15', explanation: '跌破退出线',
      }],
    })

    renderPage()

    const actionTag = await screen.findByText('退出')
    expect(actionTag.className).toContain('status-tag-blocked')
    expect(actionTag.closest('.ant-card')?.textContent).toContain('600000')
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

describe('Portfolio 适配与可访问性', () => {
  beforeEach(() => {
    mocks.tradePositions.mockResolvedValue({ positions: [position] })
    mocks.quotes.mockResolvedValue([{ Code: '600000', Price: 11 }])
  })

  it('持仓卡片落在自适应栅格里，不再写死 360px 宽度', async () => {
    renderPage()

    await screen.findByText('浦发银行')
    const grid = document.querySelector('.position-grid')
    const card = document.querySelector('.position-card') as HTMLElement | null
    expect(grid).toBeTruthy()
    expect(card).toBeTruthy()
    expect(card?.style.width).not.toBe('360px')
  })

  it('卡片可键盘聚焦，按 Enter 打开个股详情', async () => {
    renderPage()

    const card = await screen.findByLabelText('查看 浦发银行（600000）个股详情')
    expect(card.getAttribute('tabindex')).toBe('0')
    fireEvent.keyDown(card, { key: 'Enter' })
    expect((await screen.findByTestId('location')).textContent).toBe('/stock/600000/chart')
  })
})

describe('适配与可访问性 CSS 契约', () => {
  const css = readFileSync(resolve(process.cwd(), 'src/index.css'), 'utf8')

  it('持仓栅格单卡最小 280px、最大 400px，极窄容器不让位于最小宽度', () => {
    expect(css).toContain('grid-template-columns: repeat(auto-fill, minmax(min(280px, 100%), 400px))')
    expect(css).toContain('.position-card:focus-visible')
  })

  it('尊重减少动态效果，且换股进度条最多 8 秒后隐藏', () => {
    expect(css).toContain('@media (prefers-reduced-motion: reduce)')
    expect(css).toContain('revalidate-expire 8s steps(1, end) forwards')
  })
})

describe('Portfolio 卖出判断并入卡片', () => {
  it('动作标签、理由、最迟日期在同一张持仓卡片，无独立风险队列', async () => {
    mocks.tradePositions.mockResolvedValue({ positions: [position] })
    mocks.quotes.mockResolvedValue([{ Code: '600000', Price: 11 }])
    mocks.positionDecisionToday.mockResolvedValue({
      decisions: [{
        code: '600000', name: '浦发银行', action: 'exit', explanation: '触发止损',
        deadline: '2026-12-20', inferred: false, priority: 'high', executable: true,
      }],
    })

    renderPage()

    const actionTag = await screen.findByText('退出')
    expect(actionTag.className).toContain('status-tag-blocked')
    expect(screen.getByText('触发止损')).toBeTruthy()
    expect(screen.getByText('最迟 2026-12-20')).toBeTruthy()
    expect(screen.queryByText('AI 风险处置队列')).toBeNull()
    // 动作标签与持仓代码在同一张卡片内
    const card = actionTag.closest('.ant-card')
    expect(card?.textContent).toContain('600000')
  })

  it('需处理持仓排在网格前列，组合摘要显示需处理数', async () => {
    const holdPosition = { ...position, code: '000001', name: '平安银行' }
    mocks.tradePositions.mockResolvedValue({ positions: [holdPosition, position] })
    mocks.quotes.mockResolvedValue([
      { Code: '600000', Price: 11 },
      { Code: '000001', Price: 11 },
    ])
    mocks.positionDecisionToday.mockResolvedValue({
      decisions: [
        { code: '000001', name: '平安银行', action: 'hold', explanation: '继续持有', deadline: '2026-12-30', inferred: false },
        { code: '600000', name: '浦发银行', action: 'reduce', explanation: '部分止盈', deadline: '2026-12-18', inferred: false },
      ],
    })

    renderPage()

    await screen.findByText('部分止盈')
    const urgentCode = screen.getByText('600000')
    const holdCode = screen.getByText('000001')
    expect(urgentCode.compareDocumentPosition(holdCode) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    // 组合摘要里出现「需处理」及计数
    expect(screen.getByText('需处理')).toBeTruthy()
    expect(screen.getAllByText('1').length).toBeGreaterThan(0)
  })

  it('页面恰好一个 h1', async () => {
    renderPage()

    const headings = await screen.findAllByRole('heading', { level: 1 })
    expect(headings).toHaveLength(1)
  })

  it('六个术语各有一处带解释的 Term，不只在帮助折叠区', async () => {
    const { container } = renderPage()
    await screen.findByText('持仓卖出判断')

    const terms = Array.from(container.querySelectorAll('.glossary-term'))
    for (const term of ['快照', '冻结', '验证门槛', '留出验证', '买入名额', '推断依据']) {
      const matches = terms.filter((el) => el.textContent === term)
      expect(matches.length, `${term} 至少有一处 Term`).toBeGreaterThan(0)
      expect(matches[0].getAttribute('title')).toBeTruthy()
    }
  })

})
