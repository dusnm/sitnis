// A colour per category group, the same for everyone in the household:
// the default groups (pkg/taxonomy groups 1-13) by kind, a household's own
// by a stable hash of its ID (so renaming keeps it). A category takes its
// group's colour. The colours are CSS variables in app.css, with light
// and dark shades.

export type Family =
	| 'food'
	| 'drinks'
	| 'household'
	| 'kids'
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

/** The default groups' families, by group code. */
const BY_GROUP: Record<number, Family> = {
	1: 'food',
	2: 'drinks',
	3: 'household',
	4: 'kids',
	5: 'pets',
	6: 'clothes',
	7: 'home',
	8: 'health',
	9: 'school',
	10: 'transport',
	11: 'cafe',
	12: 'bills',
	13: 'other'
};

/** Ostalo's code: the group categories go in by default. */
export const OTHER_GROUP = 13;

/** The default group of each built-in category, by code (pkg/taxonomy.Groups). */
const DEFAULT_GROUP: Record<number, number> = {};
const groups: [number, number[]][] = [
	[1, [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18]],
	[2, [24, 32]],
	[3, [19, 20, 21]],
	[4, [22, 23, 35]],
	[5, [25]],
	[6, [26]],
	[7, [27, 28]],
	[8, [29]],
	[9, [30, 34, 39]],
	[10, [31, 36]],
	[11, [33]],
	[12, [37, 38]]
];
for (const [group, codes] of groups) for (const code of codes) DEFAULT_GROUP[code] = group;

/** The families a household's own groups are spread over. */
const OWN: Family[] = ['food', 'drinks', 'household', 'kids', 'pets', 'clothes', 'home', 'health', 'school', 'transport', 'cafe', 'bills'];

/** FNV-1a: a small, stable hash of a string. */
function hash(s: string): number {
	let h = 0x811c9dc5;
	for (let i = 0; i < s.length; i++) {
		h ^= s.charCodeAt(i);
		h = Math.imul(h, 0x01000193);
	}

	return h >>> 0;
}

/** A group's colour family; 'none' for no group. */
export function groupFamily(g: { id?: string; code?: number } | null | undefined): Family {
	if (!g?.id && !g?.code) return 'none';
	if (g.code && BY_GROUP[g.code]) return BY_GROUP[g.code];

	return OWN[hash(g.id ?? '') % OWN.length];
}

/** A group's colour, as a CSS value. */
export function groupColor(g: { id?: string; code?: number } | null | undefined): string {
	return `var(--cat-${groupFamily(g)})`;
}

/**
 * A category's colour family when its group isn't known: that of its
 * default group for a built-in one, Ostalo's for the household's own;
 * 'none' for no category.
 */
export function categoryFamily(c: { id?: string; code?: number } | null | undefined): Family {
	if (!c?.id && !c?.code) return 'none';

	return BY_GROUP[(c.code && DEFAULT_GROUP[c.code]) || OTHER_GROUP];
}

/** A category's colour, as a CSS value: its group's when known. */
export function categoryColor(
	c: { id?: string; code?: number } | null | undefined,
	group?: { id?: string; code?: number } | null
): string {
	if (c && group) return groupColor(group);
	return `var(--cat-${categoryFamily(c)})`;
}
