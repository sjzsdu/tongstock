import { isValidElement } from 'react'
import type { ReactNode } from 'react'
import { describe, expect, it } from 'vitest'
import { buildBreadcrumbs } from './breadcrumbs'

function labels(path: string): string[] {
  return buildBreadcrumbs(path).map((item) => {
    const title: ReactNode = item.title
    if (typeof title === 'string') return title
    if (isValidElement<{ children?: ReactNode }>(title)) return String(title.props.children)
    return ''
  })
}

/** 面包屑文案要和左侧菜单、文档 h1 一致，避免同一页面三个名字。 */
describe('buildBreadcrumbs（R-17）', () => {
  it('首页面包屑叫「今日决策」，与菜单和 h1 一致', () => {
    expect(labels('/')).toEqual(['TongStock', '今日决策'])
  })

  it('/stock/choose 不再出现「选择股票」这个第二个名字', () => {
    expect(labels('/stock/choose')).toEqual(['TongStock', '个股分析'])
    expect(labels('/stock/choose/signal')).toEqual(['TongStock', '个股分析'])
  })

  it('其它页面沿用菜单文案', () => {
    expect(labels('/portfolio')).toEqual(['TongStock', '持仓卖出'])
    expect(labels('/news')).toEqual(['TongStock', '财经资讯'])
    expect(labels('/methods/advanced')).toEqual(['TongStock', '我的选股方法', '高级研究与管理'])
  })

  it('个股详情仍按「个股分析 > 代码」展开，不误伤详情路由', () => {
    expect(labels('/stock/600000')).toEqual(['TongStock', '个股分析', '600000'])
  })

  it('未知明细段用可读标签而不是原始标识', () => {
    expect(labels('/news/event/event_abc123')).toContain('事件详情')
    expect(labels('/news/event/event_abc123')).not.toContain('event_abc123')
  })
})
