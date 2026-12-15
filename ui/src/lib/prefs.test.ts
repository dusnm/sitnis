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
		const p = { font_size: 19, color_mode: 'dark' as const, accent: 'cyan', theme: 'ponoc' };
		expect(formatCookie(p)).toBe('19.dark.cyan.ponoc');
		expect(parseCookie(`a=1; sitnis_ui=${formatCookie(p)}; b=2`)).toEqual(p);
		expect(parseCookie(`sitnis_ui=12.light.red.kontrast`)).toEqual({
			font_size: 12,
			color_mode: 'light',
			accent: 'red',
			theme: 'kontrast'
		});
	});

	it('reads a cookie from before themes as the original theme', () => {
		expect(parseCookie(`sitnis_ui=12.light.red`)).toEqual({ font_size: 12, color_mode: 'light', accent: 'red', theme: 'sitnis' });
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
		expect(sanitize({ font_size: 16.5 as number })).toEqual(DEFAULTS);
	});

	it('is a site-wide cookie for a year', () => {
		const c = cookieString(DEFAULTS, false);
		expect(c).toBe('sitnis_ui=16.system.teal.sitnis; Path=/; Max-Age=34560000; SameSite=Lax');
		expect(cookieString(DEFAULTS, true)).toMatch(/; Secure$/);
	});

	it('matches the server: 12–22 px, nine accents, teal and Sitniš by default', () => {
		expect(FONT_SIZES).toHaveLength(11);
		expect(FONT_SIZES[0]).toBe(12);
		expect(ACCENTS.map((a) => a.name)).toEqual(['orange', 'olive', 'green', 'teal', 'cyan', 'blue', 'purple', 'pink', 'red']);
		expect(THEMES.map((t) => t.name)).toEqual(['sitnis', 'racun', 'grafit', 'ponoc', 'kontrast']);
		expect(DEFAULTS).toEqual({ font_size: 16, color_mode: 'system', accent: 'teal', theme: 'sitnis' });
	});
});

describe('barColor', () => {
	const red = ACCENTS.find((a) => a.name === 'red')!;

	it('is the accent in light mode', () => {
		expect(barColor(red, false)).toBe('#c2414a');
	});

	it('is a deep tint of it in dark mode', () => {
		// 14% of #ee7a7c over Sitniš's dark page.
		expect(barColor(red, true)).toBe(mixHex('#ee7a7c', '#0e1712', 0.14));
		expect(mixHex('#ffffff', '#000000', 0.5)).toBe('#808080');
	});

	it("tints the theme's own dark page", () => {
		expect(barColor(red, true, themeOf('ponoc'))).toBe(mixHex('#ee7a7c', '#0d1220', 0.14));
		expect(barColor(red, false, themeOf('ponoc'))).toBe('#c2414a');
		expect(themeOf('nope').name).toBe('sitnis');
	});
});
