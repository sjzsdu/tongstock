// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fetchWithAccessToken } from '../api/client'
import AccessTokenModal from './AccessTokenModal'

const storage = new Map<string, string>()

beforeEach(() => {
  storage.clear()
  Object.defineProperty(window, 'localStorage', {
    configurable: true,
    value: {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => { storage.set(key, value) },
      clear: () => storage.clear(),
    },
  })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('AccessTokenModal', () => {
  it('401 弹出页面内输入框，提交令牌后重试原请求', async () => {
    const promptSpy = vi.spyOn(window, 'prompt')
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response('{}', { status: 401 }))
      .mockResolvedValueOnce(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    render(<AccessTokenModal />)

    const pending = fetchWithAccessToken('/api/today')
    expect(await screen.findByText('远程访问需要 Access Token')).toBeTruthy()

    fireEvent.change(screen.getByPlaceholderText('Access Token'), { target: { value: 'page-token' } })
    fireEvent.click(screen.getByRole('button', { name: '提交并重试' }))

    const response = await pending
    expect(response.status).toBe(200)
    expect(promptSpy).not.toHaveBeenCalled()
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(new Headers(fetchMock.mock.calls[1][1]?.headers).get('Authorization')).toBe('Bearer page-token')
    expect(window.localStorage.getItem('tongstock.access_token')).toBe('page-token')
  })

  it('取消时保留 401 响应，页面可据此显示未授权', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 401 }))
    vi.stubGlobal('fetch', fetchMock)
    render(<AccessTokenModal />)

    const pending = fetchWithAccessToken('/api/today')
    expect(await screen.findByText('远程访问需要 Access Token')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: /取\s*消/ }))

    const response = await pending
    expect(response.status).toBe(401)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(window.localStorage.getItem('tongstock.access_token')).toBeNull()
  })
})
