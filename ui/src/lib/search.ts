// The search field in the top bar: what a few typed letters find
// (GET /api/v1/search), as one list of suggestions, each a link to the
// filtered list it stands for. The first is always every item whose name
// contains the letters, which Enter opens. An amount (>3000, ~3000,
// 1000-3000, …) narrows it all to receipts and items of that amount, in
// the currency amounts are shown in.
import { GROUP } from './filters';
import { count, date, money } from './format';
import type { ShopLogo } from './types';

/** Letters needed before the field asks the server. */
export const MIN_SEARCH = 2;

/** The longest search the server takes. */
export const MAX_SEARCH = 100;

export interface SearchName {
	name: string;
	count: number;
	last_at: string;
	/** A merchant's shop logo, when it has one. */
	logo?: ShopLogo;
}

export interface SearchResults {
	merchants: SearchName[];
	items: SearchName[];
	categories: { id: string; name: string; group_id: string; group_name: string }[];
	groups: { id: string; name: string }[];
	/** Receipts of the amount searched for; empty without one. */
	expenses?: SearchExpense[];
	/** The amount as the server read it; absent without one. */
	price?: SearchPrice;
}

export interface SearchExpense {
	id: string;
	merchant: string;
	issued_at: string;
	total: number;
	currency: string;
}

/** Bounds in minor units of currency; min_total and max_total in para, inclusive. */
export interface SearchPrice {
	currency: string;
	min?: number;
	max?: number;
	min_exclusive?: boolean;
	max_exclusive?: boolean;
	exact?: boolean;
	min_total?: number;
	max_total?: number;
}

export type SuggestionKind = 'all' | 'merchants' | 'merchant' | 'item' | 'expense' | 'category' | 'group';

export interface Suggestion {
	kind: SuggestionKind;
	label: string;
	detail: string;
	href: string;
	/** The heading it is listed under; '' for the first. */
	section: string;
	/** A merchant's shop logo, shown in place of its icon. */
	logo?: ShopLogo;
}

const link = (path: string, params: Record<string, string | undefined>) => {
	const q = new URLSearchParams();
	for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
	const t = q.toString();
	return t ? `${path}?${t}` : path;
};

/** Para as the lists' min and max fields take them: "3000" or "3000,01". */
function field(para: number | undefined): string | undefined {
	if (para === undefined) return undefined;
	const whole = Math.trunc(para / 100);
	const rest = Math.abs(para % 100);
	return rest ? `${whole},${String(rest).padStart(2, '0')}` : String(whole);
}

/** The lists' amount filter for p, in dinars. */
function bounds(p: SearchPrice | undefined): Record<string, string | undefined> {
	return p ? { min: field(p.min_total), max: field(p.max_total) } : {};
}

/** Words for p: "preko 3.000,00 RSD", "od 2.700,00 do 3.300,00 RSD", … */
export function describePrice(p: SearchPrice): string {
	const m = (v: number) => money(v, p.currency);
	if (p.exact && p.min !== undefined) return `tačno ${m(p.min)}`;
	if (p.min !== undefined && p.max !== undefined) {
		if (!p.min_exclusive && !p.max_exclusive) return `od ${m(p.min)} do ${m(p.max)}`;
		return `${p.min_exclusive ? 'preko' : 'od'} ${m(p.min)}, ${p.max_exclusive ? 'ispod' : 'do'} ${m(p.max)}`;
	}
	if (p.min !== undefined) return `${p.min_exclusive ? 'preko' : 'od'} ${m(p.min)}`;
	if (p.max !== undefined) return `${p.max_exclusive ? 'ispod' : 'do'} ${m(p.max)}`;
	return '';
}

// An amount as the server reads it: 3000, 3.000, 3.000,50, 12.5.
const NUMBER = String.raw`(?:\d{1,3}(?:\.\d{3})+(?:,\d+)?|\d+(?:[.,]\d+)?)`;
/** One word of a query that is an amount: >3000, <=3.000,50, =3000, ~3000, 1000-3000. */
const AMOUNT_WORD = new RegExp(String.raw`^(?:(?:>=|<=|≥|≤|>|<|=|~)${NUMBER}|${NUMBER}-${NUMBER})$`);

/** q's words, with an operator joined to its amount and a range to one word ("> 3000" → ">3000"). */
function split(q: string): string[] {
	return q
		.replace(/(>=|<=|≥|≤|>|<|=|~)\s+(?=\d)/g, '$1')
		.replace(/(\d)\s*(?:-|–|\.\.)\s*(?=\d)/g, '$1-')
		.split(/\s+/)
		.filter(Boolean);
}

/** Whether q has an amount in it. */
export function hasPrice(q: string): boolean {
	return split(q).some((w) => AMOUNT_WORD.test(w));
}

/** What q is ready to search for: trimmed, '' while too short (an amount is enough). */
export function searchable(q: string): string {
	const s = q.trim();
	return [...s].length >= MIN_SEARCH || hasPrice(s) ? s : '';
}

/** The words of q, without its amount: what the "all" row searches items for. */
export function words(q: string): string {
	return split(q)
		.filter((w) => !AMOUNT_WORD.test(w))
		.join(' ');
}

/**
 * The suggestions for q: every item with it in the name, then the
 * merchants, item names and categories found. None when nothing was
 * found, or while the answer isn't there.
 */
export function suggestions(q: string, r: SearchResults | null): Suggestion[] {
	const s = searchable(q);
	if (!s || !r) return [];
	const expenses = r.expenses ?? [];
	if (!r.merchants.length && !r.items.length && !expenses.length && !r.categories.length && !r.groups.length) return [];

	const p = r.price;
	const amount = bounds(p);
	const text = p ? words(s) : s;
	const said = p ? describePrice(p) : '';
	// The first rows open a whole list: items with the words in their name,
	// and receipts from merchants with them in theirs. Whichever was found
	// more often comes first, so Enter opens the likelier one.
	let top: Suggestion[];
	if (!text) {
		top = [{ kind: 'all', label: 'Svi računi', detail: said, href: link('/expenses', amount), section: '' }];
	} else {
		const items: Suggestion = {
			kind: 'all',
			label: `Sve stavke sa „${text}“`,
			detail: said,
			href: link('/items', { q: text, ...amount }),
			section: ''
		};
		const shops: Suggestion = {
			kind: 'merchants',
			label: `Svi računi prodavaca sa „${text}“`,
			detail: said,
			href: link('/expenses', { merchant: text, ...amount }),
			section: ''
		};
		const m = r.merchants[0]?.count ?? 0;
		const i = r.items[0]?.count ?? 0;
		top = !m ? [items] : m >= i ? [shops, items] : [items, shops];
	}

	return [
		...top,
		...expenses.map((e): Suggestion => ({
			kind: 'expense',
			label: e.merchant,
			detail: `${money(e.total, e.currency)} · ${date(e.issued_at)}`,
			href: `/expenses/${e.id}`,
			section: 'Računi'
		})),
		...r.merchants.map((m): Suggestion => ({
			kind: 'merchant',
			logo: m.logo,
			label: m.name,
			detail: `${count(m.count, 'račun', 'računa', 'računa')} · poslednji ${date(m.last_at)}`,
			href: link('/expenses', { merchant: m.name, ...amount }),
			section: 'Prodavci'
		})),
		...r.items.map((it): Suggestion => ({
			kind: 'item',
			label: it.name,
			detail: `${count(it.count, 'put', 'puta', 'puta')} · poslednji ${date(it.last_at)}`,
			href: link('/items', { q: it.name, ...amount }),
			section: 'Stavke'
		})),
		...r.groups.map((g): Suggestion => ({
			kind: 'group',
			label: g.name,
			detail: 'Grupa kategorija',
			href: link('/items', { category: GROUP + g.id }),
			section: 'Kategorije'
		})),
		...r.categories.map((c): Suggestion => ({
			kind: 'category',
			label: c.name,
			detail: c.group_name,
			href: link('/items', { category: c.id }),
			section: 'Kategorije'
		}))
	];
}

/** The next suggestion's index from i, by step (±1), around the ends. */
export function move(i: number, step: number, length: number): number {
	if (!length) return -1;
	return (((i + step) % length) + length) % length;
}

/**
 * Whether a key press opens the search: Ctrl+K (⌘K on a Mac) anywhere,
 * or / when not typing in a field.
 */
export function opensSearch(e: { key: string; ctrlKey: boolean; metaKey: boolean; altKey: boolean }, typing: boolean): boolean {
	if (e.altKey) return false;
	if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') return true;
	return e.key === '/' && !e.ctrlKey && !e.metaKey && !typing;
}
