// @vitest-environment jsdom
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ReviewSummary from './ReviewSummary'

const mocks = vi.hoisted(() => ({ observationMethodSummary: vi.fn() }))

vi.mock('../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/client')>()
  return {
    ...actual,
    api: { ...actual.api, observationMethodSummary: mocks.observationMethodSummary },
  }
})

function renderCard() {
  return render(
    <MemoryRouter>
      <ReviewSummary methodID="method-a" methodName="方法A" limit={30} />
    </MemoryRouter>,
  )
}

beforeEach(() => mocks.observationMethodSummary.mockReset())
afterEach(() => cleanup())

describe('ReviewSummary', () => {
  it('shows recent-N hit rate with N labeled and a working 查看验证 link', async () => {
    mocks.observationMethodSummary.mockResolvedValue({ total: 30, concluded_complete: 10, hit_complete: 7 })
    const { container } = renderCard()

    expect(await screen.findByText('最近 30 次候选命中率')).toBeTruthy()
    expect(container.textContent).toContain('70.0%')
    expect(screen.getByText(/已完成完整窗口 10 \/ 最近 30 次/)).toBeTruthy()
    const link = screen.getByRole('link', { name: '查看方法A的走势验证记录' })
    expect(link.getAttribute('href')).toBe('/observations')
    expect(mocks.observationMethodSummary).toHaveBeenCalledWith('method-a', 30)
  })

  it('shows an explicit empty explanation instead of 0% when there is no history', async () => {
    mocks.observationMethodSummary.mockResolvedValue({ total: 0, concluded_complete: 0, hit_complete: 0 })
    const { container } = renderCard()

    await waitFor(() => expect(container.textContent).toContain('还没有「方法A」的走势验证记录'))
    expect(container.textContent).not.toContain('0%')
    expect(screen.getByRole('link', { name: '查看方法A的走势验证记录' })).toBeTruthy()
  })

  it('does not show 0% when observations are still ongoing', async () => {
    mocks.observationMethodSummary.mockResolvedValue({ total: 5, concluded_complete: 0, hit_complete: 0 })
    const { container } = renderCard()

    await waitFor(() => expect(container.textContent).toContain('还没有走完完整验证窗口'))
    expect(container.textContent).not.toContain('0.0%')
  })
})
