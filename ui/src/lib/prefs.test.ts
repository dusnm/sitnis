import { describe, expect, it } from 'vitest';
import {
	ACCENTS,
	barColor,
	cookieString,
	DEFAULTS,
	FONT_SIZES,
	formatCookie,
	mixHex,
	parseCookie,
	sanitize,
	THEMES,
	themeOf
} from './prefs';

describe('prefs cookie', () => {
	it('round-trips', () => {
		const p = { font_size: 19, color_mode: 'dark' as const, accent: 'cyan', theme: 'ponoc', menu_icons: true };
		expect(formatCookie(p)).toBe('19.dark.cyan.ponoc.icons');
		expect(parseCookie(`a=1; sitnis_ui=${formatCookie(p)}; b=2`)).toEqual(p);
		expect(parseCookie(`sitnis_ui=12.light.red.kontrast.labels`)).toEqual({
			font_size: 12,
			color_mode: 'light',
			accent: 'red',
			theme: 'kontrast',
			menu_icons: false
		});
	});

	it('reads an older cookie with the default theme and the labelled menu', () => {
		const old = { font_size: 12, color_mode: 'light', accent: 'red' };
		expect(parseCookie(`sitnis_ui=12.light.red`)).toEqual({ ...old, theme: 'sitnis', menu_icons: false });
		expect(parseCookie(`sitnis_ui=12.light.red.grafit`)).toEqual({ ...old, theme: 'grafit', menu_icons: false });
	});

	it('falls back to the defaults for missing or bad values', () => {
		expect(parseCookie('')).toEqual(DEFAULTS);
		expect(parseCookie('other_sitnis_ui=19.dark.cyan')).toEqual(DEFAULTS);
		expect(parseCookie('sitnis_ui=40.dark.cyan')).toEqual({ ...DEFAULTS, color_mode: 'dark', accent: 'cyan' });
		expect(parseCookie('sitnis_ui=18.sepia.gold')).toEqual({ ...DEFAULTS, font_size: 18 });
		expect(parseCookie('sitnis_ui=18.dark.red.solarized')).toEqual({
			...DEFAULTS,
			font_size: 18,
			color_mode: 'dark',
			accent: 'red'
		});
		expect(parseCookie('sitnis_ui=18.dark.red.sitnis.bottom')).toEqual({
			...DEFAULTS,
			font_size: 18,
			color_mode: 'dark',
			accent: 'red'
		});
		expect(sanitize({ font_size: 16.5 as number })).toEqual(DEFAULTS);
	});

	it('is a site-wide cookie for a year', () => {
		const c = cookieString(DEFAULTS, false);
		expect(c).toBe('sitnis_ui=16.system.teal.sitnis.labels; Path=/; Max-Age=34560000; SameSite=Lax');
		expect(cookieString(DEFAULTS, true)).toMatch(/; Secure$/);
	});

	it('matches the server: 12–22 px, nine accents, teal and Sitniš by default', () => {
		expect(FONT_SIZES).toHaveLength(11);
		expect(FONT_SIZES[0]).toBe(12);
		expect(ACCENTS.map((a) => a.name)).toEqual(['orange', 'olive', 'green', 'teal', 'cyan', 'blue', 'purple', 'pink', 'red']);
		expect(THEMES.map((t) => t.name)).toEqual(['sitnis', 'racun', 'grafit', 'ponoc', 'kontrast']);
		expect(DEFAULTS).toEqual({ font_size: 16, color_mode: 'system', accent: 'teal', theme: 'sitnis', menu_icons: false });
	});
});

describe('barColor', () => {
	it("is the theme's shade of the accent in light mode", () => {
		expect(barColor('red', false)).toBe(themeOf('sitnis').accents.red.light);
		expect(barColor('red', false, themeOf('racun'))).toBe(themeOf('racun').accents.red.light);
		expect(barColor('red', false, themeOf('racun'))).not.toBe(barColor('red', false));
	});

	it("is a deep tint of the theme's dark shade over its dark page", () => {
		const ponoc = themeOf('ponoc');
		expect(barColor('red', true, ponoc)).toBe(mixHex(ponoc.accents.red.dark, '#0d1220', 0.14));
		expect(mixHex('#ffffff', '#000000', 0.5)).toBe('#808080');
	});

	it('falls back to teal and Sitniš', () => {
		expect(barColor('nope', false)).toBe(themeOf('sitnis').accents.teal.light);
		expect(themeOf('nope').name).toBe('sitnis');
	});
});
