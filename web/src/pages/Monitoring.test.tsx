// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Monitoring from './Monitoring'

const mocks = vi.hoisted(() => ({
  monitoringReport: vi.fn(),
  monitoringAlerts: vi.fn(),
}))

vi.mock('../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/client')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      monitoringReport: mocks.monitoringReport,
      monitoringAlerts: mocks.monitoringAlerts,
    },
  }
})

const emptySummary = {
  overall_status: 'normal',
  severe_count: 0,
  significant_count: 0,
  critical_count: 0,
  decaying_count: 0,
  concentrated_count: 0,
  total_detections: 0,
  avg_hhi: 0,
}

const report = {
  health_score: 80,
  drift_summary: emptySummary,
  decay_summary: emptySummary,
  concentration_summary: emptySummary,
  alert_summary: { total_alerts: 0, critical_count: 0, active_count: 0, acked_count: 0 },
  period: { window_days: 30, start_date: '2026-12-01', end_date: '2026-12-15' },
  recommendations: [],
  drift_results: [],
  decay_results: [],
  concentration_results: [],
}

const input = { notes: [], source_label: '测试', obs_count: 0, forward_count: 0, baseline_count: 0, position_count: 0 }

beforeEach(() => {
  mocks.monitoringReport.mockResolvedValue({ report: null, input })
  mocks.monitoringAlerts.mockResolvedValue({ alerts: [], summary: null })
})

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

/** 路由级可访问性：/monitoring 的三种状态都必须恰好一个 h1（评审 round 1）。 */
describe('Monitoring 页面 h1', () => {
  it('加载态有且仅有一个 h1', () => {
    const { container } = render(<Monitoring />)
    expect(container.querySelectorAll('h1')).toHaveLength(1)
  })

  it('暂无监控数据态有且仅有一个 h1', async () => {
    const { container } = render(<Monitoring />)
    expect(await screen.findByText('暂无监控数据')).toBeTruthy()
    expect(container.querySelectorAll('h1')).toHaveLength(1)
  })

  it('有报告态有且仅有一个 h1', async () => {
    mocks.monitoringReport.mockResolvedValue({ report, input })
    const { container } = render(<Monitoring />)
    expect(await screen.findByText('范式监控概览')).toBeTruthy()
    expect(container.querySelectorAll('h1')).toHaveLength(1)
  })
})
