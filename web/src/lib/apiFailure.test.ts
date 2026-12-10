import { describe, expect, it } from 'vitest'
import { TongStockAPIError } from '../api/client'
import { describeReadFailure } from './apiFailure'

describe('describeReadFailure', () => {
  it('401 是未授权，不是空数据，也不提示服务未启动', () => {
    const failure = describeReadFailure(
      new TongStockAPIError('unauthorized', 'unauthorized', undefined, 401),
      '持仓',
    )

    expect(failure.title).toBe('未授权')
    expect(failure.unauthorized).toBe(true)
    expect(failure.detail).toContain('令牌')
    expect(failure.detail).not.toContain('请确认服务已启动')
  })

  it('500 显示带业务主体的读取失败', () => {
    const failure = describeReadFailure(
      new TongStockAPIError('internal_error', '数据库忙', undefined, 500),
      '持仓',
    )

    expect(failure.title).toBe('持仓读取失败')
    expect(failure.unauthorized).toBe(false)
    expect(failure.detail).toContain('数据库忙')
  })

  it('网络错误也归类为读取失败而不是空仓', () => {
    const failure = describeReadFailure(new TypeError('Failed to fetch'), '持仓')

    expect(failure.title).toBe('持仓读取失败')
    expect(failure.detail).not.toContain('暂无持仓')
  })
})
