// A colour per category, the same for everyone in the household: the
// built-in categories (pkg/taxonomy codes 1-38) by kind, a household's own
// by a stable hash of its ID (so renaming keeps it). The colours are CSS
// variables in app.css, with light and dark shades.

export type Family =
	| 'food'
	| 'drinks'
	| 'household'
	| 'pets'
	| 'clothes'
	| 'home'
	| 'health'
	| 'school'
	| 'transport'
	| 'cafe'
	| 'bills'
	| 'other'
	| 'none';

const byCode: Record<number, Family> = {};
const families: [Family, number[]][] = [
	['food', [1, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 22]],
	['drinks', [2, 24]],
	['household', [19, 20, 21, 23]],
	['pets', [25]],
	['clothes', [26]],
	['home', [27, 28]],
	['health', [29]],
	['school', [30, 35]],
	['transport', [31, 36]],
	['cafe', [33]],
	['bills', [37, 38]],
	['other', [32, 34]]
];
for (const [family, codes] of families) for (const code of codes) byCode[code] = family;

/** The families a household's own categories are spread over. */
const OWN: Family[] = ['food', 'drinks', 'household', 'pets', 'clothes', 'home', 'health', 'school', 'transport', 'cafe', 'bills'];

/** FNV-1a: a small, stable hash of a string. */
function hash(s: string): number {
	let h = 0x811c9dc5;
	for (let i = 0; i < s.length; i++) {
		h ^= s.charCodeAt(i);
		h = Math.imul(h, 0x01000193);
	}

	return h >>> 0;
}

/** A category's colour family; 'none' for no category. */
export function categoryFamily(c: { id?: string; code?: number } | null | undefined): Family {
	if (!c?.id && !c?.code) return 'none';
	if (c.code && byCode[c.code]) return byCode[c.code];

	return OWN[hash(c.id ?? '') % OWN.length];
}

/** A category's colour, as a CSS value. */
export function categoryColor(c: { id?: string; code?: number } | null | undefined): string {
	return `var(--cat-${categoryFamily(c)})`;
}
