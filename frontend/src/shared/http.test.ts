import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, qs, request } from './http';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('qs', () => {
  it('keeps non-empty values and encodes them', () => {
    expect(qs({ limit: 30, offset: 0, empty: '', missing: undefined, zero: 0, q: 'a b' })).toBe(
      '?limit=30&offset=0&zero=0&q=a+b',
    );
  });

  it('returns an empty string when there are no params', () => {
    expect(qs({ a: undefined, b: null, c: '' })).toBe('');
  });
});

describe('request', () => {
  it('calls /api and parses a successful JSON response', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ ok: true }), { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(request<{ ok: boolean }>('/health')).resolves.toEqual({ ok: true });
    expect(fetchMock).toHaveBeenCalledWith('/api/health', expect.objectContaining({ credentials: 'include' }));
  });

  it('maps an API error envelope to ApiError including Retry-After', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: { code: 'rate_limited', message: '请求过于频繁' } }), {
          status: 429,
          headers: { 'Retry-After': '5' },
        }),
      ),
    );

    const err = await request('/conversations').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({
      name: 'ApiError',
      status: 429,
      code: 'rate_limited',
      message: '请求过于频繁',
      retryAfter: 5,
    });
  });

  it('falls back to a generic server error when the response is not JSON', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('bad gateway', { status: 500 })));

    const err = await request('/health').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({
      status: 500,
      code: 'request_failed',
      message: '服务暂时不可用，请稍后重试',
    });
  });

  it('maps network failures to a network_error ApiError', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('fetch failed')));

    const err = await request('/health').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({
      status: 0,
      code: 'network_error',
      message: '网络连接失败，请检查网络后重试',
    });
  });
});
