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
	/** '1' for only the expenses you bookmarked. */
	bookmarked: string;
	/** Stavke only: 'counted' for the lines that count as spending, 'outside' for those people outside the household had. */
	outside: string;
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
	bookmarked: 'bookmarked',
	outside: 'outside',
	sort: 'sort'
};

// The category filter's value for items without a category (and
// receipts without items or a group), and the prefix of a group
// ("group:<id>"): its categories' items and its receipts without items.
export const UNCATEGORIZED = 'none';
export const GROUP = 'group:';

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

// The API's parameters of a category filter: one category, a group, or
// none.
export function categoryQuery(category: string) {
	return {
		category_id: category && category !== UNCATEGORIZED && !category.startsWith(GROUP) ? [category] : undefined,
		category_group_id: category.startsWith(GROUP) ? [category.slice(GROUP.length)] : undefined,
		uncategorized: category === UNCATEGORIZED ? true : undefined
	};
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
export function filterQuery(f: Filters) {
	return {
		q: f.q || undefined,
		merchant: f.merchant || undefined,
		...categoryQuery(f.category),
		owner_id: f.owner || undefined,
		min_total: toPara(f.min),
		max_total: toPara(f.max),
		from: dayStart(f.from),
		to: nextDayStart(f.to),
		bookmarked: f.bookmarked ? true : undefined,
		outside: f.outside || undefined,
		sort: f.sort || undefined
	};
}
