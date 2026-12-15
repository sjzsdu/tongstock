import { describe, it, expect } from 'vitest'
import {
  HOME_TITLE,
  clampTitle,
  headingForPath,
  indexTitle,
  stockTitle,
  titleForPath,
  withBrand,
} from './pageTitle'

describe('pageTitle', () => {
  describe('titleForPath', () => {
    it('首页用品牌句', () => {
      expect(titleForPath('/')).toBe('TongStock · AI 投资决策')
      expect(HOME_TITLE).toBe('TongStock · AI 投资决策')
    })

    it('常规页面用「页面 · TongStock」', () => {
      expect(titleForPath('/watchlist')).toBe('自选股 · TongStock')
      expect(titleForPath('/screen')).toBe('信号筛选 · TongStock')
      expect(titleForPath('/blocks')).toBe('股票池 · TongStock')
      expect(titleForPath('/agent')).toBe('AI 助手 · TongStock')
      expect(titleForPath('/news')).toBe('财经资讯 · TongStock')
      expect(titleForPath('/news/event/abc123')).toBe('热点事件 · TongStock')
      expect(titleForPath('/settings')).toBe('配置 · TongStock')
      expect(titleForPath('/methods')).toBe('我的选股方法 · TongStock')
      expect(titleForPath('/methods/advanced')).toBe('高级研究与管理 · TongStock')
      expect(titleForPath('/methods/selection/selection-123')).toBe('今日候选股票 · TongStock')
    })

    it('选股页优先于个股详情匹配', () => {
      expect(titleForPath('/stock/choose')).toBe('个股分析 · TongStock')
      expect(titleForPath('/stock/choose/signal')).toBe('个股分析 · TongStock')
    })

    it('个股详情先用代码占位，等行情返回后由页面覆盖', () => {
      expect(titleForPath('/stock/601688')).toBe('个股 601688 · TongStock')
      expect(titleForPath('/stock/601688/chart')).toBe('个股 601688 · TongStock')
    })

    it('指数详情带名称', () => {
      expect(titleForPath('/index/999999')).toBe('上证指数 · TongStock')
      expect(titleForPath('/index/399300/chart')).toBe('沪深300 · TongStock')
      expect(titleForPath('/index/888888')).toBe('指数 888888 · TongStock')
    })

    it('未知路由兜底', () => {
      expect(titleForPath('/nope')).toBe('页面不存在 · TongStock')
      expect(titleForPath('/stock')).toBe('个股分析 · TongStock')
    })
  })

  describe('headingForPath（文档级 h1）', () => {
    it('首页 h1 与菜单、面包屑同为「今日决策」', () => {
      expect(headingForPath('/')).toBe('今日决策')
      expect(headingForPath('')).toBe('今日决策')
    })

    it('常规页面 h1 去掉品牌后缀', () => {
      expect(headingForPath('/stock/choose')).toBe('个股分析')
      expect(headingForPath('/portfolio')).toBe('持仓卖出')
      expect(headingForPath('/methods/selection/selection-123')).toBe('今日候选股票')
      expect(headingForPath('/news/event/abc123')).toBe('热点事件')
    })

    it('详情页 h1 按路由稳定，不依赖异步数据', () => {
      expect(headingForPath('/stock/601688/chart')).toBe('个股 601688')
      expect(headingForPath('/index/999999')).toBe('上证指数')
    })

    it('未知路由也有 h1，文档大纲不会出现空标题', () => {
      expect(headingForPath('/nope')).toBe('页面不存在')
    })
  })

  describe('详情页标题', () => {
    it('股票标题带名称与代码', () => {
      expect(stockTitle('华泰证券', '601688')).toBe('华泰证券(601688) · TongStock')
      expect(stockTitle('华泰证券', '')).toBe('华泰证券 · TongStock')
    })

    it('指数标题查不到名称时用代码', () => {
      expect(indexTitle('399006')).toBe('创业板指 · TongStock')
      expect(indexTitle('000001')).toBe('指数 000001 · TongStock')
    })
  })

  describe('clampTitle', () => {
    it('短标题原样返回并归一空白', () => {
      expect(clampTitle('  中美  关税 谈判  ')).toBe('中美 关税 谈判')
    })

    it('超长标题截断并加省略号', () => {
      const title = '美联储议息会议落地'.repeat(10)
      const clipped = clampTitle(title, 20)
      expect(clipped).toHaveLength(21)
      expect(clipped.endsWith('…')).toBe(true)
    })

    it('默认上限 30 字', () => {
      expect(clampTitle('一'.repeat(30))).toBe('一'.repeat(30))
      expect(clampTitle('一'.repeat(31))).toBe(`${'一'.repeat(30)}…`)
    })
  })

  it('withBrand 拼品牌后缀', () => {
    expect(withBrand('自选股')).toBe('自选股 · TongStock')
  })
})
