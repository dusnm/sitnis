// The filters of the Troškovi tab, shared by Računi (/expenses) and
// Stavke (/items): the same panel, the same URL parameters, so switching
// between them keeps the filters. They live in the URL, so a filtered list
// can be bookmarked and survives a reload. Amounts are in dinars there,
// dates are YYYY-MM-DD (Belgrade days).
import { fromLocalInput, parseMoney } from './format';

export interface Filters {
	q: string;
	merchant: string;
	category: string;
	owner: string;
	min: string;
	max: string;
	from: string;
	to: string;
	sort: string;
}

// The URL parameter of each filter.
export const KEYS: Record<keyof Filters, string> = {
	q: 'q',
	merchant: 'merchant',
	category: 'category',
	owner: 'owner',
	min: 'min',
	max: 'max',
	from: 'from',
	to: 'to',
	sort: 'sort'
};

// The category filter's value for items without a category, and the
// prefix of one for every category in a group ("group:<id>").
export const UNCATEGORIZED = 'none';
export const GROUP = 'group:';

// A category ID nothing has: an empty group matches no item.
const NO_MATCH = '00000000-0000-0000-0000-000000000000';

export function readFilters(sp: { get(name: string): string | null }): Filters {
	const f = {} as Filters;
	for (const [k, name] of Object.entries(KEYS)) f[k as keyof Filters] = sp.get(name) ?? '';
	return f;
}

export function noFilters(): Filters {
	return readFilters(new URLSearchParams());
}

// How many filters narrow the list (the order isn't one).
export function activeCount(f: Filters): number {
	return Object.entries(f).filter(([k, v]) => v && k !== 'sort').length;
}

// The URL's query for f ("" without filters), with a page offset.
export function filterSearch(f: Filters, offset = 0): string {
	const sp = new URLSearchParams();
	for (const [k, name] of Object.entries(KEYS)) {
		const v = f[k as keyof Filters].trim();
		if (v) sp.set(name, v);
	}

	if (offset) sp.set('offset', String(offset));
	const qs = sp.toString();
	return qs ? `?${qs}` : '';
}

// The category IDs of a category filter: one category, or a group's.
export function categoryIDs(category: string, list: { id: string; group_id?: string }[]): string[] | undefined {
	if (!category || category === UNCATEGORIZED) return undefined;
	if (!category.startsWith(GROUP)) return [category];
	const group = category.slice(GROUP.length);
	const ids = list.filter((c) => c.group_id === group).map((c) => c.id);
	return ids.length ? ids : [NO_MATCH];
}

// Days are Belgrade days, like the dates shown in the lists.
function dayStart(d: string): string | undefined {
	return d ? fromLocalInput(d) : undefined;
}

function nextDayStart(d: string): string | undefined {
	if (!d) return undefined;
	const next = new Date(`${d}T00:00:00Z`);
	next.setUTCDate(next.getUTCDate() + 1);
	return fromLocalInput(next.toISOString().slice(0, 10));
}

function toPara(s: string): number | undefined {
	const v = s ? parseMoney(s) : null;
	return v === null ? undefined : v;
}

// The API's query for f, the same for GET /expenses, /items and
// /items/export. On /expenses the amounts bound a receipt's total and the
// name and category keep receipts with such an item; on /items they're
// the item's own.
export function filterQuery(f: Filters, categories: { id: string; group_id?: string }[]) {
	return {
		q: f.q || undefined,
		merchant: f.merchant || undefined,
		category_id: categoryIDs(f.category, categories),
		uncategorized: f.category === UNCATEGORIZED ? true : undefined,
		owner_id: f.owner || undefined,
		min_total: toPara(f.min),
		max_total: toPara(f.max),
		from: dayStart(f.from),
		to: nextDayStart(f.to),
		sort: f.sort || undefined
	};
}
