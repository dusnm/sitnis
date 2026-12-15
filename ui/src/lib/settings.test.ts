import { beforeEach, describe, expect, it, vi } from 'vitest';
import { configure, saveSession } from './api';
import { loadSettings, saving, settings } from './settings.svelte';

const json = (body: unknown) =>
	new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
	saving.status = 'idle';
	const store = new Map<string, string>();
	configure({
		storage: {
			getItem: (k) => store.get(k) ?? null,
			setItem: (k, v) => void store.set(k, v),
			removeItem: (k) => void store.delete(k)
		},
		now: () => Date.parse('2026-12-02T10:00:00Z')
	});
	saveSession({
		token: 't',
		token_expires_at: '2026-12-02T11:00:00Z',
		session_id: 's',
		session_expires_at: '',
		totp_required: false
	});
});

describe('loadSettings', () => {
	it("applies this device's saved settings", async () => {
		// As read from this device's cookie.
		Object.assign(settings, { font_size: 13, color_mode: 'light', accent: 'olive', theme: 'sitnis', menu_icons: false });
		configure({
			fetch: vi.fn(async () =>
				json({
					data: {
						font_size: 20,
						color_mode: 'dark',
						accent: 'teal',
						theme: 'racun',
						menu_icons: true,
						updated_at: '2026-12-01T09:00:00Z'
					}
				})
			) as never
		});

		await loadSettings();
		expect({ ...settings }).toEqual({ font_size: 20, color_mode: 'dark', accent: 'teal', theme: 'racun', menu_icons: true });
	});

	it('ignores saved values it does not know', async () => {
		configure({
			fetch: vi.fn(async () =>
				json({
					data: {
						font_size: 99,
						color_mode: 'dark',
						accent: 'gold',
						theme: 'solarized',
						menu_icons: 'yes',
						updated_at: '2026-12-01T09:00:00Z'
					}
				})
			) as never
		});

		await loadSettings();
		expect({ ...settings }).toEqual({ font_size: 16, color_mode: 'dark', accent: 'teal', theme: 'sitnis', menu_icons: false });
	});

	it("saves the cookie's settings for a device the server doesn't know yet", async () => {
		Object.assign(settings, { font_size: 18, color_mode: 'dark', accent: 'pink', theme: 'grafit', menu_icons: true });
		const sent: unknown[] = [];
		configure({
			fetch: vi.fn(async (_url: string, init: RequestInit) => {
				if (init.method === 'PUT') {
					sent.push(JSON.parse(init.body as string));
					return json({ data: { ...(sent[0] as object), updated_at: '2026-12-02T10:00:00Z' } });
				}

				return json({ data: { font_size: 16, color_mode: 'system', accent: 'red' } });
			}) as never
		});

		await loadSettings();
		expect(sent).toEqual([{ font_size: 18, color_mode: 'dark', accent: 'pink', theme: 'grafit', menu_icons: true }]);
		expect({ ...settings }).toEqual({ font_size: 18, color_mode: 'dark', accent: 'pink', theme: 'grafit', menu_icons: true });
		expect(saving.status).toBe('saved');
	});
});
