// Interface preferences: the palette, the limits, and the cookie that
// carries them to the next page load (read before paint by the inline
// script in app.html, which must agree with parseCookie).

export type ColorMode = 'system' | 'light' | 'dark';

export interface Prefs {
	font_size: number;
	color_mode: ColorMode;
	accent: string;
}

export interface Accent {
	name: string;
	/** Serbian name, for screen readers. */
	label: string;
	/** The accent in light and dark mode (as in app.css). */
	light: string;
	dark: string;
}

export const ACCENTS: Accent[] = [
	{ name: 'orange', label: 'Narandžasta', light: '#b35c00', dark: '#e0913a' },
	{ name: 'olive', label: 'Maslinasta', light: '#6b6d00', dark: '#a8a832' },
	{ name: 'green', label: 'Zelena', light: '#1f7a4d', dark: '#4fbf86' },
	{ name: 'teal', label: 'Tirkizna', light: '#007a72', dark: '#2ab5a8' },
	{ name: 'cyan', label: 'Cijan', light: '#0072a3', dark: '#22aee0' },
	{ name: 'blue', label: 'Plava', light: '#1a5fd0', dark: '#3d9bff' },
	{ name: 'purple', label: 'Ljubičasta', light: '#6b4bc4', dark: '#a98cf0' },
	{ name: 'pink', label: 'Roze', light: '#b8327a', dark: '#ea6fb0' },
	{ name: 'red', label: 'Crvena', light: '#c2414a', dark: '#ee7a7c' }
];

export const MIN_FONT = 12;
export const MAX_FONT = 22;
export const FONT_SIZES = Array.from({ length: MAX_FONT - MIN_FONT + 1 }, (_, i) => MIN_FONT + i);
export const COLOR_MODES: ColorMode[] = ['dark', 'light', 'system'];

export const DEFAULTS: Prefs = { font_size: 16, color_mode: 'system', accent: 'teal' };

export const COOKIE = 'sitnis_ui';

/** Keeps only valid values, filling the rest from the defaults. */
export function sanitize(p: Partial<Prefs>): Prefs {
	const font = Number(p.font_size);
	return {
		font_size: Number.isInteger(font) && font >= MIN_FONT && font <= MAX_FONT ? font : DEFAULTS.font_size,
		color_mode: COLOR_MODES.includes(p.color_mode as ColorMode) ? (p.color_mode as ColorMode) : DEFAULTS.color_mode,
		accent: ACCENTS.some((a) => a.name === p.accent) ? (p.accent as string) : DEFAULTS.accent
	};
}

/** The cookie's value, e.g. "16.system.teal". */
export function formatCookie(p: Prefs): string {
	return `${p.font_size}.${p.color_mode}.${p.accent}`;
}

/** Reads the preferences from a Cookie header (document.cookie). */
export function parseCookie(cookies: string): Prefs {
	const m = cookies.match(/(?:^|;\s*)sitnis_ui=(\d+)\.([a-z]+)\.([a-z]+)/);
	if (!m) return { ...DEFAULTS };

	return sanitize({ font_size: Number(m[1]), color_mode: m[2] as ColorMode, accent: m[3] });
}

/** 400 days, the longest browsers keep a cookie; renewed on every write. */
export const COOKIE_MAX_AGE = 400 * 24 * 60 * 60;

/** The Set-Cookie string for document.cookie: the whole site. */
export function cookieString(p: Prefs, secure: boolean): string {
	return `${COOKIE}=${formatCookie(p)}; Path=/; Max-Age=${COOKIE_MAX_AGE}; SameSite=Lax${secure ? '; Secure' : ''}`;
}
