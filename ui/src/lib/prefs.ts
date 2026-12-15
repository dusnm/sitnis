// Interface preferences: the palette, the limits, and the cookie that
// carries them to the next page load (read before paint by the inline
// script in app.html, which must agree with parseCookie).

export type ColorMode = 'system' | 'light' | 'dark';

export interface Prefs {
	font_size: number;
	color_mode: ColorMode;
	accent: string;
	theme: string;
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

/** A theme's neutral colors in one mode (as app.css --bg, --surface …). */
export interface Palette {
	bg: string;
	surface: string;
	surface2: string;
	text: string;
	muted: string;
	border: string;
}

export interface Theme {
	name: string;
	/** Serbian name, shown under the preview. */
	label: string;
	light: Palette;
	dark: Palette;
}

/** The themes, as app.css defines them (themes.test.ts checks they agree). */
export const THEMES: Theme[] = [
	{
		name: 'sitnis',
		label: 'Sitniš',
		light: { bg: '#eaf0e8', surface: '#fafcf9', surface2: '#e0e8dc', text: '#18231b', muted: '#56665b', border: '#cfdbc9' },
		dark: { bg: '#0e1712', surface: '#16231b', surface2: '#1f3026', text: '#e3ede6', muted: '#93a89a', border: '#2a3d31' }
	},
	{
		name: 'racun',
		label: 'Račun',
		light: { bg: '#f2e8d2', surface: '#fffaee', surface2: '#eadcbf', text: '#2b2015', muted: '#6b5a40', border: '#d9c8a6' },
		dark: { bg: '#1c150e', surface: '#2a2017', surface2: '#362a1e', text: '#f2e7d2', muted: '#b4a286', border: '#4b3b2a' }
	},
	{
		name: 'grafit',
		label: 'Grafit',
		light: { bg: '#e4e4e4', surface: '#ffffff', surface2: '#f0f0f0', text: '#111111', muted: '#575757', border: '#cccccc' },
		dark: { bg: '#000000', surface: '#141414', surface2: '#222222', text: '#f2f2f2', muted: '#a6a6a6', border: '#333333' }
	},
	{
		name: 'ponoc',
		label: 'Ponoć',
		light: { bg: '#f2f4f8', surface: '#ffffff', surface2: '#e9edf4', text: '#161c2b', muted: '#5c6578', border: '#dce1eb' },
		dark: { bg: '#0d1220', surface: '#151c2e', surface2: '#1e263b', text: '#e4e8f2', muted: '#9aa4ba', border: '#2a3349' }
	},
	{
		name: 'kontrast',
		label: 'Visok kontrast',
		light: { bg: '#ffffff', surface: '#ffffff', surface2: '#ebebeb', text: '#000000', muted: '#3b3b3b', border: '#6b6b6b' },
		dark: { bg: '#000000', surface: '#0d0d0d', surface2: '#1f1f1f', text: '#ffffff', muted: '#cccccc', border: '#8f8f8f' }
	}
];

export const MIN_FONT = 12;
export const MAX_FONT = 22;
export const FONT_SIZES = Array.from({ length: MAX_FONT - MIN_FONT + 1 }, (_, i) => MIN_FONT + i);
export const COLOR_MODES: ColorMode[] = ['dark', 'light', 'system'];

export const DEFAULTS: Prefs = { font_size: 16, color_mode: 'system', accent: 'teal', theme: 'sitnis' };

export const COOKIE = 'sitnis_ui';

/** Keeps only valid values, filling the rest from the defaults. */
export function sanitize(p: Partial<Prefs>): Prefs {
	const font = Number(p.font_size);
	return {
		font_size: Number.isInteger(font) && font >= MIN_FONT && font <= MAX_FONT ? font : DEFAULTS.font_size,
		color_mode: COLOR_MODES.includes(p.color_mode as ColorMode) ? (p.color_mode as ColorMode) : DEFAULTS.color_mode,
		accent: ACCENTS.some((a) => a.name === p.accent) ? (p.accent as string) : DEFAULTS.accent,
		theme: THEMES.some((t) => t.name === p.theme) ? (p.theme as string) : DEFAULTS.theme
	};
}

/** The cookie's value, e.g. "16.system.teal.sitnis". */
export function formatCookie(p: Prefs): string {
	return `${p.font_size}.${p.color_mode}.${p.accent}.${p.theme}`;
}

/**
 * Reads the preferences from a Cookie header (document.cookie). A cookie
 * from before themes has no fourth part: the default theme.
 */
export function parseCookie(cookies: string): Prefs {
	const m = cookies.match(/(?:^|;\s*)sitnis_ui=(\d+)\.([a-z]+)\.([a-z]+)(?:\.([a-z]+))?/);
	if (!m) return { ...DEFAULTS };

	return sanitize({ font_size: Number(m[1]), color_mode: m[2] as ColorMode, accent: m[3], theme: m[4] });
}

/** 400 days, the longest browsers keep a cookie; renewed on every write. */
export const COOKIE_MAX_AGE = 400 * 24 * 60 * 60;

/** The Set-Cookie string for document.cookie: the whole site. */
export function cookieString(p: Prefs, secure: boolean): string {
	return `${COOKIE}=${formatCookie(p)}; Path=/; Max-Age=${COOKIE_MAX_AGE}; SameSite=Lax${secure ? '; Secure' : ''}`;
}

/** "#rrggbb" mixed with another: share of a (0–1), as CSS color-mix in sRGB. */
export function mixHex(a: string, b: string, share: number): string {
	const ch = (hex: string, i: number) => parseInt(hex.slice(1 + 2 * i, 3 + 2 * i), 16);
	return (
		'#' +
		[0, 1, 2]
			.map((i) => Math.round(ch(a, i) * share + ch(b, i) * (1 - share)))
			.map((v) => v.toString(16).padStart(2, '0'))
			.join('')
	);
}

/** A theme by name; the default one for an unknown name. */
export function themeOf(name: string): Theme {
	return THEMES.find((t) => t.name === name) ?? THEMES[0];
}

/**
 * The header's color, for the browser's toolbar: the accent in light mode,
 * 14% of it over the theme's page in dark mode (as app.css --bar-bg).
 */
export function barColor(accent: Accent, dark: boolean, theme: Theme = THEMES[0]): string {
	return dark ? mixHex(accent.dark, theme.dark.bg, 0.14) : accent.light;
}
