import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const css = readFileSync(fileURLToPath(new URL('./index.css', import.meta.url)), 'utf8')

/**
 * 这些契约无法靠组件渲染验证（样式由浏览器/媒体查询决定），
 * 直接锁定源码中的关键规则，防止后续调整时静默回退。
 */
describe('index.css 可访问性与设计 token 契约', () => {
  it('尊重 prefers-reduced-motion：停掉无限动画与过渡', () => {
    const block = css.match(/@media \(prefers-reduced-motion: reduce\) \{[\s\S]*?\n\}/)?.[0]
    expect(block).toBeTruthy()
    expect(block).toContain('animation-iteration-count: 1 !important')
    expect(block).toContain('animation-duration: 0.01ms !important')
    expect(block).toContain('transition-duration: 0.01ms !important')
  })

  it('定义视觉隐藏 h1 工具类，文档大纲不破坏布局', () => {
    expect(css).toContain('.sr-only')
    expect(css).toContain('clip: rect(0, 0, 0, 0)')
  })

  it('提供间距与字阶 token', () => {
    expect(css).toContain('--space-1: 4px')
    expect(css).toContain('--space-4: 16px')
    expect(css).toContain('--font-size-base: 13px')
    expect(css).toContain('--font-size-2xl: 24px')
  })

  it('热度榜时间戳对比度达到 WCAG AA（不再用 #64748b）', () => {
    const block = css.match(/\.news-hot-age \{[\s\S]*?\n\}/)?.[0]
    expect(block).toContain('#94a3b8')
    expect(block).not.toContain('#64748b')
  })
})
