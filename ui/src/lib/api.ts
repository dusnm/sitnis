// The API client: JSON over /api/v1 with the session's bearer token,
// refreshed shortly before it expires (or once on 401 invalid_token), one
// refresh at a time however many requests wait for it.

import type { PageMeta, Session } from './types';

/** An API error: the problem's message, code and per-field messages. */
export class ApiError extends Error {
	constructor(
		readonly status: number,
		message: string,
		readonly code?: string,
		/** Field messages by field ("email", "items/0/name") or parameter. */
		readonly fields: Record<string, string> = {}
	) {
		super(message);
	}
}

interface Stored {
	token: string;
	expiresAt: number;
}

interface Deps {
	fetch: typeof fetch;
	storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
	now: () => number;
	/** Called when the session ends (refresh refused). */
	onSignedOut: () => void;
}

const KEY = 'sitnis.session';
/** Refresh this long before the token expires. */
const MARGIN = 30_000;

let deps: Deps = {
	fetch: (...a) => globalThis.fetch(...a),
	storage: typeof localStorage !== 'undefined' ? localStorage : new Map() as never,
	now: () => Date.now(),
	onSignedOut: () => {}
};

/** Replaces the client's environment (tests; the app's sign-out hook). */
export function configure(d: Partial<Deps>) {
	deps = { ...deps, ...d };
}

function stored(): Stored | null {
	const raw = deps.storage.getItem(KEY);
	if (!raw) return null;
	try {
		return JSON.parse(raw) as Stored;
	} catch {
		return null;
	}
}

/** Keeps a session's token. */
export function saveSession(s: Session) {
	deps.storage.setItem(KEY, JSON.stringify({ token: s.token, expiresAt: Date.parse(s.token_expires_at) }));
}

export function clearSession() {
	deps.storage.removeItem(KEY);
}

export function hasSession(): boolean {
	return stored() !== null;
}

/**
 * A refresh's outcome. Only `ended` (the server refused the session) signs
 * out; `offline` (no network, or the server down) keeps the session, so an
 * installed app opened without internet stays signed in and tries again on
 * the next request.
 */
type Refreshed = 'ok' | 'ended' | 'offline';

let refreshing: Promise<Refreshed> | null = null;

/** Exchanges the token for a new one. */
function refresh(): Promise<Refreshed> {
	refreshing ??= (async (): Promise<Refreshed> => {
		try {
			const s = stored();
			if (!s) return 'ended';
			const res = await deps.fetch('/api/v1/auth/refresh', {
				method: 'POST',
				headers: { Accept: 'application/json', Authorization: `Bearer ${s.token}` }
			});
			if (res.status >= 500) return 'offline';
			if (!res.ok) return 'ended';
			saveSession(((await res.json()) as { data: Session }).data);
			return 'ok';
		} catch {
			return 'offline';
		} finally {
			refreshing = null;
		}
	})();

	return refreshing;
}

/** What a request throws when it can't reach the server (message() says so). */
class Offline extends Error {
	constructor() {
		super('The server could not be reached.');
	}
}

function signOut() {
	clearSession();
	deps.onSignedOut();
}

export interface Options {
	body?: unknown;
	query?: Record<string, string | number | boolean | string[] | undefined | null>;
	/** Send no session token (sign in, register). */
	anonymous?: boolean;
	/** Send this token instead of the session's (the TOTP step). */
	token?: string;
	/** Send this file or blob as the body as is (e.g. a photo). */
	raw?: Blob;
	/** Return the response body as a Blob (e.g. an image). */
	blob?: boolean;
}

export interface Result<T> {
	data: T;
	meta?: PageMeta;
	status: number;
}

/** Calls the API; throws ApiError. */
export async function call<T>(method: string, path: string, opts: Options = {}): Promise<Result<T>> {
	const send = async (): Promise<Response> => {
		let token = opts.token;
		if (!token && !opts.anonymous) {
			let s = stored();
			if (s && s.expiresAt - deps.now() < MARGIN) {
				const r = await refresh();
				if (r === 'offline') throw new Offline();
				if (r === 'ended') {
					signOut();
					throw new ApiError(401, 'Sesija je istekla. Prijavite se ponovo.', 'invalid_token');
				}

				s = stored();
			}

			token = s?.token;
		}

		const headers: Record<string, string> = { Accept: opts.blob ? '*/*' : 'application/json' };
		if (token) headers.Authorization = `Bearer ${token}`;
		if (opts.raw) headers['Content-Type'] = opts.raw.type || 'application/octet-stream';
		else if (opts.body !== undefined) headers['Content-Type'] = 'application/json';

		return deps.fetch(url(path, opts.query), {
			method,
			headers,
			body: opts.raw ?? (opts.body === undefined ? undefined : JSON.stringify(opts.body))
		});
	};

	let res = await send();

	if (res.status === 401 && !opts.anonymous && !opts.token && hasSession()) {
		const problem = await res.clone().json().catch(() => ({}));
		if (problem?.code === 'invalid_token') {
			const r = await refresh();
			if (r === 'ok') res = await send();
			else if (r === 'offline') throw new Offline();
			else signOut();
		}
	}

	if (res.status === 204) return { data: undefined as T, status: 204 };
	if (opts.blob && res.ok) return { data: (await res.blob()) as T, status: res.status };

	const body = await res.json().catch(() => null);
	if (!res.ok) throw toError(res.status, body);

	return { data: body?.data as T, meta: body?.meta, status: res.status };
}

function url(path: string, query?: Options['query']): string {
	const q = new URLSearchParams();
	for (const [k, v] of Object.entries(query ?? {})) {
		if (v === undefined || v === null || v === '' || v === false) continue;
		for (const one of Array.isArray(v) ? v : [v]) q.append(k, String(one));
	}

	const s = q.toString();

	return `/api/v1${path}${s ? `?${s}` : ''}`;
}

/** Turns an RFC 9457 problem into an ApiError. */
export function toError(status: number, problem: unknown): ApiError {
	const p = (problem ?? {}) as {
		detail?: string;
		title?: string;
		code?: string;
		errors?: { pointer?: string; parameter?: string; detail: string }[];
	};

	const fields: Record<string, string> = {};
	for (const e of p.errors ?? []) {
		const key = (e.pointer ?? '').replace(/^\//, '') || e.parameter || '';
		if (key && !fields[key]) fields[key] = e.detail;
	}

	const message =
		p.detail ||
		(status >= 500 ? 'Server trenutno ne odgovara. Pokušajte ponovo.' : p.title) ||
		'Nešto nije u redu.';

	return new ApiError(status, message, p.code, fields);
}

export const get = <T>(path: string, opts?: Options) => call<T>('GET', path, opts);
export const post = <T>(path: string, body?: unknown, opts?: Options) => call<T>('POST', path, { ...opts, body });
export const put = <T>(path: string, body?: unknown, opts?: Options) => call<T>('PUT', path, { ...opts, body });
export const del = <T>(path: string, opts?: Options) => call<T>('DELETE', path, opts);
