import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { THEMES, type Palette } from './prefs';

// WCAG 2 relative luminance and contrast ratio.
function luminance(hex: string): number {
	const [r, g, b] = [1, 3, 5].map((i) => {
		const c = parseInt(hex.slice(i, i + 2), 16) / 255;
		return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
	});
	return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
	const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
	return (hi + 0.05) / (lo + 0.05);
}

// Read from disk: vitest hands CSS imports over empty.
const css = readFileSync(new URL('../app.css', import.meta.url), 'utf8');

const vars: Record<keyof Palette, string> = {
	bg: '--bg',
	surface: '--surface',
	surface2: '--surface-2',
	text: '--text',
	muted: '--muted',
	border: '--border'
};

/** A theme's block in app.css: its light-dark() pairs by variable. */
function cssPalettes(name: string): { light: Palette; dark: Palette } {
	const block = css.match(new RegExp(`\\[data-theme='${name}'\\] \\{([^}]*)\\}`))?.[1] ?? '';
	const light = {} as Palette;
	const dark = {} as Palette;
	for (const [key, v] of Object.entries(vars) as [keyof Palette, string][]) {
		const m = block.match(new RegExp(`\\s${v}: light-dark\\((#[0-9a-f]{6}), (#[0-9a-f]{6})\\);`));
		light[key] = m?.[1] ?? '';
		dark[key] = m?.[2] ?? '';
	}
	return { light, dark };
}

describe('themes', () => {
	for (const t of THEMES) {
		it(`${t.name} matches app.css`, () => {
			expect(cssPalettes(t.name)).toEqual({ light: t.light, dark: t.dark });
		});

		for (const mode of ['light', 'dark'] as const) {
			it(`${t.name} (${mode}) keeps text readable on every background`, () => {
				const p = t[mode];
				const need = t.name === 'kontrast' ? 7 : 4.5;
				for (const fg of [p.text, p.muted]) {
					for (const bg of [p.bg, p.surface, p.surface2]) {
						expect(contrast(fg, bg), `${fg} on ${bg}`).toBeGreaterThanOrEqual(need);
					}
				}
			});
		}
	}

	it('measures contrast as WCAG does', () => {
		expect(contrast('#000000', '#ffffff')).toBeCloseTo(21);
		expect(contrast('#777777', '#ffffff')).toBeCloseTo(4.48, 2);
	});
});
