// Interface settings for this device: applied to <html> at once, kept in
// a cookie for the next page load, and saved on the server for this user
// and device (the server knows the device from the session). Screens
// differ, so other devices keep their own. When loading, the server's
// copy for this device wins; a device it has none for (a first sign-in
// here) seeds it from the cookie.

import { get, put } from './api';
import { ACCENTS, barColor, cookieString, DEFAULTS, parseCookie, sanitize, themeOf, type Prefs } from './prefs';

const browser = typeof document !== 'undefined';

export const settings = $state<Prefs>(browser ? parseCookie(document.cookie) : { ...DEFAULTS });

/** The last save, shown next to the controls. */
export const saving = $state({ status: 'idle' as 'idle' | 'saving' | 'saved' | 'error' });

/** Applies the settings to the page (and the browser's toolbar color). */
export function apply(p: Prefs = settings) {
	if (!browser) return;
	const html = document.documentElement;
	html.style.fontSize = `${p.font_size}px`;
	html.dataset.mode = p.color_mode;
	html.dataset.accent = p.accent;
	html.dataset.theme = p.theme;

	const dark = p.color_mode === 'dark' || (p.color_mode === 'system' && matchMedia('(prefers-color-scheme: dark)').matches);
	const accent = ACCENTS.find((a) => a.name === p.accent);
	const bar = accent && barColor(accent, dark, themeOf(p.theme));
	if (bar) document.querySelector('meta[name="theme-color"]')?.setAttribute('content', bar);
}

function remember(p: Prefs) {
	if (browser) document.cookie = cookieString(p, location.protocol === 'https:');
}

let timer: ReturnType<typeof setTimeout> | undefined;

/** Changes settings: applied and remembered now, saved shortly after. */
export function update(patch: Partial<Prefs>) {
	Object.assign(settings, sanitize({ ...settings, ...patch }));
	apply();
	remember(settings);

	clearTimeout(timer);
	saving.status = 'saving';
	timer = setTimeout(save, 400);
}

async function save() {
	try {
		await put('/settings', { ...settings });
		saving.status = 'saved';
	} catch (err) {
		saving.status = 'error';
	}
}

/**
 * Loads this device's settings from the server. Saved ones win (it's
 * the same device, so they normally match the cookie); with none saved
 * yet, the cookie's are saved, so a new sign-in keeps the device's look.
 */
export async function loadSettings(): Promise<Prefs> {
	const { data } = await get<Prefs & { updated_at?: string }>('/settings');

	// A change made while loading is newer; it's being saved.
	if (saving.status === 'saving') return settings;

	if (data.updated_at) {
		Object.assign(settings, sanitize(data));
		apply();
	} else {
		await save();
	}

	remember(settings);
	return settings;
}
