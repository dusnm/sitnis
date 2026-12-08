import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, call, clearSession, configure, refreshSession, saveSession, setEmailNotifications, toError } from './api';

const json = (status: number, body: unknown) =>
	new Response(status === 204 ? null : JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const session = (token: string, inMs: number) => ({
	token,
	token_expires_at: new Date(now + inMs).toISOString(),
	session_id: 's',
	session_expires_at: '',
	totp_required: false
});

let now = Date.parse('2026-12-02T10:00:00Z');
let store: Map<string, string>;
let signedOut: number;
let unverified: number;

beforeEach(() => {
	store = new Map();
	signedOut = 0;
	unverified = 0;
	configure({
		onUnverified: () => unverified++,
		storage: { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => void store.set(k, v), removeItem: (k) => void store.delete(k) },
		now: () => now,
		onSignedOut: () => signedOut++
	});
});

describe('call', () => {
	it('sends the token and unwraps data and meta', async () => {
		saveSession(session('t1', 600_000));
		const fetch = vi.fn(async (url: string, init: RequestInit) => {
			expect(url).toBe('/api/v1/items?category_id=a&category_id=b&min_total=5');
			expect((init.headers as Record<string, string>).Authorization).toBe('Bearer t1');
			return json(200, { data: [1], meta: { total: 9, limit: 1, offset: 0 } });
		});
		configure({ fetch: fetch as never });

		const r = await call<number[]>('GET', '/items', { query: { category_id: ['a', 'b'], min_total: 5, q: '', uncategorized: false } });
		expect(r.data).toEqual([1]);
		expect(r.meta?.total).toBe(9);
	});

	it('refreshes once for concurrent requests before the token expires', async () => {
		saveSession(session('old', 10_000)); // inside the 30 s margin
		let refreshes = 0;
		const fetch = vi.fn(async (url: string, init: RequestInit) => {
			if (url === '/api/v1/auth/refresh') {
				refreshes++;
				expect((init.headers as Record<string, string>).Authorization).toBe('Bearer old');
				await new Promise((r) => setTimeout(r, 5));
				return json(200, { data: session('new', 900_000) });
			}
			expect((init.headers as Record<string, string>).Authorization).toBe('Bearer new');
			return json(200, { data: 'ok' });
		});
		configure({ fetch: fetch as never });

		await Promise.all([call('GET', '/a'), call('GET', '/b'), call('GET', '/c')]);
		expect(refreshes).toBe(1);
	});

	it('retries once after 401 invalid_token, and signs out when refresh fails', async () => {
		saveSession(session('t', 600_000));
		let calls = 0;
		configure({
			fetch: (async (url: string) => {
				if (url === '/api/v1/auth/refresh') return json(401, { code: 'invalid_token' });
				calls++;
				return json(401, { title: 'Unauthorized', code: 'invalid_token', detail: 'The session has ended; sign in again.' });
			}) as never
		});

		await expect(call('GET', '/expenses')).rejects.toBeInstanceOf(ApiError);
		expect(calls).toBe(1);
		expect(signedOut).toBe(1);
		expect(store.size).toBe(0);
	});

	it('keeps the session when the refresh fails for lack of network', async () => {
		// An installed app opened offline after the token expired.
		saveSession(session('t', 10_000));
		configure({
			fetch: (async () => {
				throw new TypeError('Failed to fetch');
			}) as never
		});

		const err = await call('GET', '/expenses').catch((e) => e);
		expect(err).toBeInstanceOf(Error);
		expect(err).not.toBeInstanceOf(ApiError);
		expect(signedOut).toBe(0);
		expect(store.size).toBe(1);

		// Back online: the refresh goes through and the request with it.
		configure({
			fetch: (async (url: string) =>
				url === '/api/v1/auth/refresh' ? json(200, { data: session('t2', 600_000) }) : json(200, { data: [1] })) as never
		});
		expect((await call<number[]>('GET', '/expenses')).data).toEqual([1]);
		expect(signedOut).toBe(0);
	});

	it('keeps the session when the server is down during a refresh after 401', async () => {
		saveSession(session('t', 600_000));
		configure({
			fetch: (async (url: string) =>
				url === '/api/v1/auth/refresh' ? json(503, {}) : json(401, { code: 'invalid_token' })) as never
		});

		await expect(call('GET', '/expenses')).rejects.not.toBeInstanceOf(ApiError);
		expect(signedOut).toBe(0);
		expect(store.size).toBe(1);
	});

	it('signs out when the server refuses the refresh before expiry', async () => {
		saveSession(session('t', 10_000));
		configure({ fetch: (async () => json(401, { code: 'invalid_token' })) as never });

		await expect(call('GET', '/expenses')).rejects.toBeInstanceOf(ApiError);
		expect(signedOut).toBe(1);
		expect(store.size).toBe(0);
	});

	it('handles 204 and anonymous calls', async () => {
		clearSession();
		configure({
			fetch: (async (_url: string, init: RequestInit) => {
				expect((init.headers as Record<string, string>).Authorization).toBeUndefined();
				return json(204, null);
			}) as never
		});

		expect((await call('POST', '/auth/logout', { anonymous: true })).status).toBe(204);
	});
});

describe('email', () => {
	it('reports 403 email_unverified, still throwing it', async () => {
		saveSession(session('t', 600_000));
		configure({ fetch: (async () => json(403, { title: 'Forbidden', code: 'email_unverified' })) as never });

		const err = await call('GET', '/expenses').catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.code).toBe('email_unverified');
		expect(unverified).toBe(1);
		expect(signedOut).toBe(0);
		expect(store.size).toBe(1);
	});

	it('leaves other 403s alone', async () => {
		saveSession(session('t', 600_000));
		configure({ fetch: (async () => json(403, { title: 'Forbidden', code: 'forbidden' })) as never });

		await expect(call('GET', '/expenses')).rejects.toBeInstanceOf(ApiError);
		expect(unverified).toBe(0);
	});

	it('refreshes on demand after confirming, and keeps the new token', async () => {
		saveSession(session('old', 600_000));
		configure({
			fetch: (async (url: string) => {
				expect(url).toBe('/api/v1/auth/refresh');
				return json(200, { data: session('full', 900_000) });
			}) as never
		});

		expect(await refreshSession()).toBe('ok');
		expect(JSON.parse(store.get('sitnis.session')!).token).toBe('full');
	});

	it('sends notification emails as a partial update with the name', async () => {
		saveSession(session('t', 600_000));
		configure({
			fetch: (async (url: string, init: RequestInit) => {
				expect(url).toBe('/api/v1/profile');
				expect(init.method).toBe('PUT');
				expect(JSON.parse(init.body as string)).toEqual({ display_name: 'Ana', email_notifications: { security: false } });
				return json(200, { data: { display_name: 'Ana' } });
			}) as never
		});

		expect((await setEmailNotifications('Ana', { security: false })).display_name).toBe('Ana');
	});
});

describe('toError', () => {
	it('reads the problem, with field messages by pointer or parameter', () => {
		const e = toError(422, {
			title: 'Unprocessable Entity',
			detail: 'Invalid fields.',
			code: 'validation_error',
			errors: [
				{ pointer: '/email', detail: 'is required' },
				{ parameter: 'min_total', detail: 'must be a whole number' }
			]
		});
		expect(e.message).toBe('Invalid fields.');
		expect(e.code).toBe('validation_error');
		expect(e.fields).toEqual({ email: 'is required', min_total: 'must be a whole number' });
	});

	it('has a Serbian message for server errors', () => {
		expect(toError(502, null).message).toContain('Server');
	});
});
