import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { ACCENTS, mixHex, THEMES, type Palette, type Shade } from './prefs';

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

/** A theme's block's accent shades: --accent-<name> by name. */
function cssAccents(name: string): Record<string, Shade> {
	const block = css.match(new RegExp(`\\[data-theme='${name}'\\] \\{([^}]*)\\}`))?.[1] ?? '';
	const out: Record<string, Shade> = {};
	for (const m of block.matchAll(/--accent-([a-z]+): light-dark\((#[0-9a-f]{6}), (#[0-9a-f]{6})\);/g)) {
		out[m[1]] = { light: m[2], dark: m[3] };
	}
	return out;
}

// The website (website/style.css) copies the default theme's palette and teal.
const site = readFileSync(new URL('../../../website/style.css', import.meta.url), 'utf8');

/** The site's palette and its --accent: the :root block that sets --bg. */
function sitePalette(): { light: Palette; dark: Palette; accent: Shade } {
	const block = [...site.matchAll(/:root \{([^}]*)\}/g)].map((m) => m[1]).find((b) => b.includes('--bg:')) ?? '';
	const pair = (v: string) => block.match(new RegExp(`\\s${v}: light-dark\\((#[0-9a-f]{6}), (#[0-9a-f]{6})\\);`));
	const light = {} as Palette;
	const dark = {} as Palette;
	for (const [key, v] of Object.entries(vars) as [keyof Palette, string][]) {
		light[key] = pair(v)?.[1] ?? '';
		dark[key] = pair(v)?.[2] ?? '';
	}
	const accent = pair('--accent');

	return { light, dark, accent: { light: accent?.[1] ?? '', dark: accent?.[2] ?? '' } };
}

// Text on an accent background (buttons, the header), from :root.
const onAccent = css.match(/--on-accent: light-dark\((#[0-9a-f]{6}), (#[0-9a-f]{6})\);/)!;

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

	it("the default theme matches the website's style.css, with its teal", () => {
		const t = THEMES[0];
		expect(t.name).toBe('sitnis');
		expect(sitePalette()).toEqual({ light: t.light, dark: t.dark, accent: t.accents.teal });
	});

	for (const t of THEMES) {
		it(`${t.name} has every accent, as app.css does`, () => {
			expect(Object.keys(t.accents)).toEqual(ACCENTS.map((a) => a.name));
			expect(cssAccents(t.name)).toEqual(t.accents);
		});

		for (const mode of ['light', 'dark'] as const) {
			it(`${t.name} (${mode}) keeps every accent readable`, () => {
				const p = t[mode];
				const need = t.name === 'kontrast' ? 7 : 4.5;
				const on = onAccent[mode === 'light' ? 1 : 2];
				for (const [name, shade] of Object.entries(t.accents)) {
					const accent = shade[mode];
					// As app.css --accent-soft: 14% of the accent over the surface.
					const soft = mixHex(accent, p.surface, 0.14);
					for (const bg of [p.bg, p.surface, p.surface2, soft]) {
						expect(contrast(accent, bg), `${name} ${accent} on ${bg}`).toBeGreaterThanOrEqual(need);
					}
					expect(contrast(on, accent), `${on} on ${name} ${accent}`).toBeGreaterThanOrEqual(4.5);
				}
			});
		}
	}

	it('measures contrast as WCAG does', () => {
		expect(contrast('#000000', '#ffffff')).toBeCloseTo(21);
		expect(contrast('#777777', '#ffffff')).toBeCloseTo(4.48, 2);
	});
});
