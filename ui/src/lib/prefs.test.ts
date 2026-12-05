import { describe, expect, it } from 'vitest';
import { ACCENTS, barColor, cookieString, DEFAULTS, FONT_SIZES, formatCookie, mixHex, parseCookie, sanitize } from './prefs';

describe('prefs cookie', () => {
	it('round-trips', () => {
		const p = { font_size: 19, color_mode: 'dark' as const, accent: 'cyan' };
		expect(formatCookie(p)).toBe('19.dark.cyan');
		expect(parseCookie(`a=1; sitnis_ui=${formatCookie(p)}; b=2`)).toEqual(p);
		expect(parseCookie(`sitnis_ui=12.light.red`)).toEqual({ font_size: 12, color_mode: 'light', accent: 'red' });
	});

	it('falls back to the defaults for missing or bad values', () => {
		expect(parseCookie('')).toEqual(DEFAULTS);
		expect(parseCookie('other_sitnis_ui=19.dark.cyan')).toEqual(DEFAULTS);
		expect(parseCookie('sitnis_ui=40.dark.cyan')).toEqual({ ...DEFAULTS, color_mode: 'dark', accent: 'cyan' });
		expect(parseCookie('sitnis_ui=18.sepia.gold')).toEqual({ ...DEFAULTS, font_size: 18 });
		expect(sanitize({ font_size: 16.5 as number })).toEqual(DEFAULTS);
	});

	it('is a site-wide cookie for a year', () => {
		const c = cookieString(DEFAULTS, false);
		expect(c).toBe('sitnis_ui=16.system.teal; Path=/; Max-Age=34560000; SameSite=Lax');
		expect(cookieString(DEFAULTS, true)).toMatch(/; Secure$/);
	});

	it('matches the server: 12–22 px and nine accents, red by default', () => {
		expect(FONT_SIZES).toHaveLength(11);
		expect(FONT_SIZES[0]).toBe(12);
		expect(ACCENTS.map((a) => a.name)).toEqual(['orange', 'olive', 'green', 'teal', 'cyan', 'blue', 'purple', 'pink', 'red']);
		expect(DEFAULTS).toEqual({ font_size: 16, color_mode: 'system', accent: 'teal' });
	});
});

describe('barColor', () => {
	const red = ACCENTS.find((a) => a.name === 'red')!;

	it('is the accent in light mode', () => {
		expect(barColor(red, false)).toBe('#c2414a');
	});

	it('is a deep tint of it in dark mode', () => {
		// 14% of #ee7a7c over #111412.
		expect(barColor(red, true)).toBe(mixHex('#ee7a7c', '#111412', 0.14));
		expect(mixHex('#ffffff', '#000000', 0.5)).toBe('#808080');
	});
});
