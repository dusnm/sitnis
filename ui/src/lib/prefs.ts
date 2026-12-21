// Interface preferences: the palette, the limits, and the cookie that
// carries them to the next page load (read before paint by the inline
// script in app.html, which must agree with parseCookie).

export type ColorMode = 'system' | 'light' | 'dark';

export interface Prefs {
	font_size: number;
	color_mode: ColorMode;
	accent: string;
	theme: string;
	/** The menu on a computer (a column on the left) as icons only. */
	menu_icons: boolean;
	/** A phone's bottom bar, left to right: two before Skeniraj, two after. */
	phone_tabs: PhoneTab[];
}

/** The pages a phone's bottom bar can hold (pkg/models PhoneTabs). */
export const PHONE_TABS = ['home', 'expenses', 'search', 'inbox', 'stats', 'obligations', 'household', 'files', 'settings'] as const;
export type PhoneTab = (typeof PHONE_TABS)[number];
/** How many: two on each side of Skeniraj. */
export const PHONE_TAB_COUNT = 4;
export const DEFAULT_PHONE_TABS: PhoneTab[] = ['home', 'expenses', 'search', 'inbox'];

/** Whether tabs are four different pages a bar can hold. */
export function validPhoneTabs(tabs: unknown): tabs is PhoneTab[] {
	return Array.isArray(tabs) && tabs.length === PHONE_TAB_COUNT && tabs.every((t, i) => PHONE_TABS.includes(t) && tabs.indexOf(t) === i);
}

export interface Accent {
	name: string;
	/** Serbian name, for screen readers. */
	label: string;
}

/** An accent's shade in one theme, light and dark (as app.css --accent-<name>). */
export interface Shade {
	light: string;
	dark: string;
}

export const ACCENTS: Accent[] = [
	{ name: 'orange', label: 'Narandžasta' },
	{ name: 'olive', label: 'Maslinasta' },
	{ name: 'green', label: 'Zelena' },
	{ name: 'teal', label: 'Tirkizna' },
	{ name: 'cyan', label: 'Cijan' },
	{ name: 'blue', label: 'Plava' },
	{ name: 'purple', label: 'Ljubičasta' },
	{ name: 'pink', label: 'Roze' },
	{ name: 'red', label: 'Crvena' }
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
	/** Each accent's shade in this theme, by name. */
	accents: Record<string, Shade>;
}

/** The themes, as app.css defines them (themes.test.ts checks they agree). */
export const THEMES: Theme[] = [
	{
		name: 'sitnis',
		label: 'Sitniš',
		light: { bg: '#eaf0e8', surface: '#fafcf9', surface2: '#e0e8dc', text: '#18231b', muted: '#56665b', border: '#cfdbc9' },
		dark: { bg: '#0e1712', surface: '#16231b', surface2: '#1f3026', text: '#e3ede6', muted: '#93a89a', border: '#2a3d31' },
		accents: {
			orange: { light: '#9f5101', dark: '#e0913a' },
			olive: { light: '#686a00', dark: '#a8a832' },
			green: { light: '#167448', dark: '#4fbf86' },
			teal: { light: '#00736b', dark: '#2ab5a8' },
			cyan: { light: '#006c9b', dark: '#22aee0' },
			blue: { light: '#1a5fd0', dark: '#3d9bff' },
			purple: { light: '#6b4bc4', dark: '#a98cf0' },
			pink: { light: '#b42e77', dark: '#ea6fb0' },
			red: { light: '#b73641', dark: '#ee7a7c' }
		}
	},
	{
		name: 'racun',
		label: 'Račun',
		light: { bg: '#f2e8d2', surface: '#fffaee', surface2: '#eadcbf', text: '#2b2015', muted: '#6b5a40', border: '#d9c8a6' },
		dark: { bg: '#1c150e', surface: '#2a2017', surface2: '#362a1e', text: '#f2e7d2', muted: '#b4a286', border: '#4b3b2a' },
		accents: {
			orange: { light: '#915110', dark: '#d49756' },
			olive: { light: '#6a621b', dark: '#b0a44d' },
			green: { light: '#386c42', dark: '#73b983' },
			teal: { light: '#216c66', dark: '#52b1a6' },
			cyan: { light: '#21678e', dark: '#4eacd3' },
			blue: { light: '#2a5eb6', dark: '#579dec' },
			purple: { light: '#6751af', dark: '#a791e1' },
			pink: { light: '#a53a63', dark: '#e27ba1' },
			red: { light: '#a34238', dark: '#e18579' }
		}
	},
	{
		name: 'grafit',
		label: 'Grafit',
		light: { bg: '#e4e4e4', surface: '#ffffff', surface2: '#f0f0f0', text: '#111111', muted: '#575757', border: '#cccccc' },
		dark: { bg: '#000000', surface: '#141414', surface2: '#222222', text: '#f2f2f2', muted: '#a6a6a6', border: '#333333' },
		accents: {
			orange: { light: '#9d5104', dark: '#da944a' },
			olive: { light: '#676915', dark: '#a7a844' },
			green: { light: '#25724a', dark: '#5cbd89' },
			teal: { light: '#13716a', dark: '#42b3a7' },
			cyan: { light: '#156c97', dark: '#3cadda' },
			blue: { light: '#2661c6', dark: '#4a9cf5' },
			purple: { light: '#6a50bb', dark: '#a88fe8' },
			pink: { light: '#ae3875', dark: '#e475ae' },
			red: { light: '#b03e45', dark: '#e77f80' }
		}
	},
	{
		name: 'ponoc',
		label: 'Ponoć',
		light: { bg: '#f2f4f8', surface: '#ffffff', surface2: '#e9edf4', text: '#161c2b', muted: '#5c6578', border: '#dce1eb' },
		dark: { bg: '#0d1220', surface: '#151c2e', surface2: '#1e263b', text: '#e4e8f2', muted: '#9aa4ba', border: '#2a3349' },
		accents: {
			orange: { light: '#a25305', dark: '#e38f2e' },
			olive: { light: '#6b6d04', dark: '#a8a824' },
			green: { light: '#077755', dark: '#29c292' },
			teal: { light: '#097474', dark: '#06b5b3' },
			cyan: { light: '#006ea5', dark: '#23ace8' },
			blue: { light: '#045ed6', dark: '#409bfe' },
			purple: { light: '#5f4dce', dark: '#9d8ffa' },
			pink: { light: '#b52e8a', dark: '#e76dc0' },
			red: { light: '#bd3340', dark: '#f2777a' }
		}
	},
	{
		name: 'kontrast',
		label: 'Visok kontrast',
		light: { bg: '#ffffff', surface: '#ffffff', surface2: '#ebebeb', text: '#000000', muted: '#3b3b3b', border: '#6b6b6b' },
		dark: { bg: '#000000', surface: '#0d0d0d', surface2: '#1f1f1f', text: '#ffffff', muted: '#cccccc', border: '#8f8f8f' },
		accents: {
			orange: { light: '#743a03', dark: '#f49828' },
			olive: { light: '#4c4d02', dark: '#b4b41a' },
			green: { light: '#005531', dark: '#38c583' },
			teal: { light: '#03534e', dark: '#0dc2b3' },
			cyan: { light: '#014e71', dark: '#00baf2' },
			blue: { light: '#0042a6', dark: '#6eb2ff' },
			purple: { light: '#5723b4', dark: '#b99ffe' },
			pink: { light: '#8c0257', dark: '#fe86c4' },
			red: { light: '#920222', dark: '#ff8d8e' }
		}
	}
];

export const MIN_FONT = 12;
export const MAX_FONT = 22;
export const FONT_SIZES = Array.from({ length: MAX_FONT - MIN_FONT + 1 }, (_, i) => MIN_FONT + i);
export const COLOR_MODES: ColorMode[] = ['dark', 'light', 'system'];

export const DEFAULTS: Prefs = {
	font_size: 16,
	color_mode: 'system',
	accent: 'teal',
	theme: 'sitnis',
	menu_icons: false,
	phone_tabs: DEFAULT_PHONE_TABS
};

export const COOKIE = 'sitnis_ui';

/** Keeps only valid values, filling the rest from the defaults. */
export function sanitize(p: Partial<Prefs>): Prefs {
	const font = Number(p.font_size);
	return {
		font_size: Number.isInteger(font) && font >= MIN_FONT && font <= MAX_FONT ? font : DEFAULTS.font_size,
		color_mode: COLOR_MODES.includes(p.color_mode as ColorMode) ? (p.color_mode as ColorMode) : DEFAULTS.color_mode,
		accent: ACCENTS.some((a) => a.name === p.accent) ? (p.accent as string) : DEFAULTS.accent,
		theme: THEMES.some((t) => t.name === p.theme) ? (p.theme as string) : DEFAULTS.theme,
		menu_icons: p.menu_icons === true,
		phone_tabs: validPhoneTabs(p.phone_tabs) ? [...p.phone_tabs] : [...DEFAULT_PHONE_TABS]
	};
}

/**
 * The cookie's value, e.g. "16.system.teal.sitnis.labels.home-expenses-search-inbox"
 * ("icons" for icons only; the phone's bottom bar last).
 */
export function formatCookie(p: Prefs): string {
	return `${p.font_size}.${p.color_mode}.${p.accent}.${p.theme}.${p.menu_icons ? 'icons' : 'labels'}.${p.phone_tabs.join('-')}`;
}

/**
 * Reads the preferences from a Cookie header (document.cookie). An older
 * cookie may end before the theme, the menu or the bottom bar: the
 * defaults for those.
 */
export function parseCookie(cookies: string): Prefs {
	const m = cookies.match(/(?:^|;\s*)sitnis_ui=(\d+)\.([a-z]+)\.([a-z]+)(?:\.([a-z]+))?(?:\.([a-z]+))?(?:\.([a-z-]+))?/);
	if (!m) return { ...DEFAULTS };

	return sanitize({
		font_size: Number(m[1]),
		color_mode: m[2] as ColorMode,
		accent: m[3],
		theme: m[4],
		menu_icons: m[5] === 'icons',
		phone_tabs: m[6]?.split('-') as PhoneTab[] | undefined
	});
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
export function barColor(accent: string, dark: boolean, theme: Theme = THEMES[0]): string {
	const shade = theme.accents[accent] ?? theme.accents[DEFAULTS.accent];
	return dark ? mixHex(shade.dark, theme.dark.bg, 0.14) : shade.light;
}
