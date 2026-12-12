// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it } from 'vitest'
import ObservationCreateButton from './ObservationCreateButton'
import type { SelectionCandidate } from '../api/client'

const candidate = {
  code: '600519',
  triggers: [{ method_id: 'm', method_name: '方法A', method_version_id: 'v', score: 1, facts: [] }],
} as unknown as SelectionCandidate

function renderButton(props: Partial<React.ComponentProps<typeof ObservationCreateButton>> = {}) {
  return render(
    <MemoryRouter>
      <ObservationCreateButton runID="r" candidate={candidate} {...props} />
    </MemoryRouter>,
  )
}

afterEach(() => cleanup())

describe('ObservationCreateButton', () => {
  it('候选行用「跟踪这只」文案，带明确 aria-label 且键盘可达', () => {
    renderButton({ label: '跟踪这只', link: true })
    const button = screen.getByRole('button', { name: '跟踪这只 600519' })
    expect(button.textContent).toBe('跟踪这只')
    button.focus()
    expect(document.activeElement).toBe(button)
  })

  it('其它调用点保留「加入走势验证」文案', () => {
    renderButton()
    expect(screen.getByRole('button', { name: '加入走势验证 600519' })).toBeTruthy()
  })
})
