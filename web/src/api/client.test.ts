import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api, fetchWithAccessToken, setTokenRequester, TongStockAPIError } from './client'

const storage = new Map<string, string>()

beforeEach(() => {
  storage.clear()
  vi.stubGlobal('window', {
    localStorage: {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => storage.set(key, value),
    },
    prompt: vi.fn(),
  })
})

describe('structured API errors', () => {
  it('throws a stable coded error instead of classifying localized text', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      error: { code: 'not_found', message: '请求的资源不存在', request_id: 'req-1' },
    }), {
      status: 404,
      headers: { 'Content-Type': 'application/json' },
    })))

    const error = await api.quote('600000').catch((reason) => reason)

    expect(error).toBeInstanceOf(TongStockAPIError)
    expect(error.code).toBe('not_found')
    expect(error.requestId).toBe('req-1')
  })
})

afterEach(() => {
  setTokenRequester(null)
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('fetchWithAccessToken', () => {
  it('does not add authorization for a successful local request', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)

    const response = await fetchWithAccessToken('/api/quote')

    expect(response.status).toBe(200)
    const headers = new Headers(fetchMock.mock.calls[0][1]?.headers)
    expect(headers.has('Authorization')).toBe(false)
  })

  it('asks the registered in-page requester once on 401, stores the token, and retries', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response('{}', { status: 401 }))
      .mockResolvedValueOnce(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    const requester = vi.fn().mockResolvedValue('secret')
    setTokenRequester(requester)

    const response = await fetchWithAccessToken('/api/quote')

    expect(requester).toHaveBeenCalledTimes(1)
    expect(window.prompt).not.toHaveBeenCalled()
    expect(response.status).toBe(200)
    expect(fetchMock).toHaveBeenCalledTimes(2)
    const retryHeaders = new Headers(fetchMock.mock.calls[1][1]?.headers)
    expect(retryHeaders.get('Authorization')).toBe('Bearer secret')
    expect(storage.get('tongstock.access_token')).toBe('secret')
  })

  it('keeps the 401 response when the in-page requester is cancelled', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 401 }))
    vi.stubGlobal('fetch', fetchMock)
    setTokenRequester(vi.fn().mockResolvedValue(null))

    const response = await fetchWithAccessToken('/api/quote')

    expect(response.status).toBe(401)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(storage.has('tongstock.access_token')).toBe(false)
  })

  it('shares one in-page token prompt across concurrent 401s', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 401 }))
    vi.stubGlobal('fetch', fetchMock)
    let resolvePrompt: (token: string | null) => void = () => {};
    const requester = vi.fn(() => new Promise<string | null>((resolve) => { resolvePrompt = resolve }))
    setTokenRequester(requester)

    const first = fetchWithAccessToken('/api/today')
    const second = fetchWithAccessToken('/api/positions')
    await Promise.resolve()
    expect(requester).toHaveBeenCalledTimes(1)
    resolvePrompt('shared-token')
    await Promise.all([first, second])

    expect(requester).toHaveBeenCalledTimes(1)
    expect(fetchMock).toHaveBeenCalledTimes(4)
    expect(storage.get('tongstock.access_token')).toBe('shared-token')
  })
})

describe('snapshot state screening', () => {
  it('sends all state conditions and the transition as one structured filter', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ results: [] }), { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    const filter = {
      conditions: [{ dim: 'cross' as const, state: 'buy' as const }, { dim: 'osc' as const, state: 'neutral' as const }],
      transition: { dim: 'cross' as const, from: ['sell' as const, 'neutral' as const], to: 'buy' as const, within_days: 5 },
    }
    await api.screen('000001,600000', 'day', filter, '2026-11-10')
    const url = new URL(fetchMock.mock.calls[0][0], 'http://localhost')
    expect(url.searchParams.has('signals')).toBe(false)
    expect(JSON.parse(url.searchParams.get('state_filter')!)).toEqual(filter)
    expect(url.searchParams.get('date')).toBe('2026-11-10')
    expect(url.searchParams.get('codes')).toBe('000001,600000')
  })
})
