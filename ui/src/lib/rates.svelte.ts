// The NBS official middle exchange rates, as the server converts with
// them, and exact conversion between currencies. An amount converts at
// the list in effect on its own day (GET /exchange-rates/days), so a past
// expense keeps its value; one still to come at today's (GET
// /exchange-rates).

import { get } from './api';
import { dayKey, minorUnits, money } from './format';

export interface Rate {
	currency: string;
	unit: number;
	/** Dinars per unit, exact decimal (e.g. "117.65"). */
	middle: string;
	minor_units: number;
}

export interface RateList {
	list_date: string;
	nbs_no: number;
	rates: Rate[];
	source: string;
}

export const rates = $state({ list: null as RateList | null, loadedOn: '' });

/** Today in Belgrade (YYYY-MM-DD). */
export const today = () => dayKey(new Date().toISOString());

/** Loads the list once a day; null when the server has none yet. */
export async function loadRates(): Promise<RateList | null> {
	if (rates.loadedOn === today()) return rates.list;
	try {
		rates.list = (await get<RateList>('/exchange-rates')).data;
	} catch {
		rates.list = null;
	}
	rates.loadedOn = today();

	return rates.list;
}

export function resetRates() {
	rates.list = null;
	rates.loadedOn = '';
	byDay.days = {};
	byDay.lists = {};
	asked.clear();
	queued.clear();
}

/**
 * The lists of past days loaded so far: days maps a day (YYYY-MM-DD) to
 * its list's date in lists, or '' when the server has none.
 */
export const byDay = $state({ days: {} as Record<string, string>, lists: {} as Record<string, RateList> });

/** Days asked for (loaded or loading), and those waiting to be. */
const asked = new Set<string>();
const queued = new Set<string>();
let flushing: Promise<void> | null = null;

/** The server's cap on days per request. */
const MAX_DAYS = 100;

/** Loads the queued days' lists, a request per MAX_DAYS. */
async function flush() {
	await Promise.resolve();
	const days = [...queued];
	queued.clear();
	flushing = null;

	for (let i = 0; i < days.length; i += MAX_DAYS) {
		const chunk = days.slice(i, i + MAX_DAYS);
		const q = chunk.map((d) => `day=${d}`).join('&');
		try {
			const r = (await get<{ days: Record<string, string>; lists: RateList[] }>(`/exchange-rates/days?${q}`)).data;
			for (const l of r.lists) byDay.lists[l.list_date] = l;
			for (const d of chunk) byDay.days[d] = r.days[d] ?? '';
		} catch {
			// Asked again next time it's needed.
			for (const d of chunk) asked.delete(d);
		}
	}
}

/**
 * The list an amount of day (a timestamp or YYYY-MM-DD) converts at: the
 * one in effect on that day (Belgrade), today's for today and days still
 * to come. undefined while it loads (it is fetched, a request for every
 * day asked for at once); null when there is none.
 */
export function listOn(day: string | undefined): RateList | null | undefined {
	if (!day) return rates.list;
	const d = dayKey(day);
	if (d >= today()) return rates.list;

	const date = byDay.days[d];
	if (date !== undefined) return date ? (byDay.lists[date] ?? null) : null;

	if (!asked.has(d)) {
		asked.add(d);
		queued.add(d);
		flushing ??= flush();
	}

	return undefined;
}

const SCALE = 6;

/** "117.65" → 117650000n (×10^6); rates have at most 6 decimals. */
function scaled(decimal: string): bigint {
	const m = /^(\d+)(?:\.(\d{1,6}))?$/.exec(decimal);
	if (!m) throw new Error(`bad rate ${decimal}`);
	return BigInt(m[1] + (m[2] ?? '').padEnd(SCALE, '0'));
}

/** Dinars per one major unit of currency, as a fraction n/d (×10^6). */
function perUnit(list: RateList | null | undefined, currency: string): [bigint, bigint] | null {
	if (currency === 'RSD') return [10n ** BigInt(SCALE), 1n];
	const r = list?.rates.find((x) => x.currency === currency);
	return r ? [scaled(r.middle), BigInt(r.unit)] : null;
}

/** Divides, rounding half away from zero (as the server). */
function roundDiv(num: bigint, den: bigint): bigint {
	const neg = num < 0n !== den < 0n;
	const n = num < 0n ? -num : num;
	const d = den < 0n ? -den : den;
	let q = n / d;
	if ((n % d) * 2n >= d) q += 1n;
	return neg ? -q : q;
}

/**
 * Converts an amount in minor units of from to minor units of to with a
 * list, exactly as the server; null when either currency has no rate.
 */
export function convert(list: RateList | null, minor: number, from: string, to: string): number | null {
	if (from === to) return minor;
	if (!list) return null;

	const f = perUnit(list, from);
	const t = perUnit(list, to);
	if (!f || !t) return null;

	// minor × (fN/fU) ÷ (tN/tU) × 10^minor(to) ÷ 10^minor(from)
	const num = BigInt(minor) * f[0] * t[1] * 10n ** BigInt(minorUnits(to));
	const den = f[1] * t[0] * 10n ** BigInt(minorUnits(from));

	return Number(roundDiv(num, den));
}

/** An exact fraction [num, den], den > 0. */
type Frac = [bigint, bigint];

function gcd(a: bigint, b: bigint): bigint {
	a = a < 0n ? -a : a;
	while (b) [a, b] = [b, a % b];
	return a;
}

function addFrac(a: Frac, b: Frac): Frac {
	const n = a[0] * b[1] + b[0] * a[1];
	const d = a[1] * b[1];
	const g = gcd(n, d) || 1n;
	return [n / g, d / g];
}

/**
 * An amount's value in dinars ×10^6, exactly, at list's rate (none needed
 * for dinars); null without one.
 */
function dinars(list: RateList | null | undefined, minor: number, from: string): Frac | null {
	const f = perUnit(list, from);
	if (!f) return null;
	return [BigInt(minor) * f[0], f[1] * 10n ** BigInt(minorUnits(from))];
}

/** Dinars ×10^6 in minor units of to at list's rate, rounded; null without one. */
function fromDinars(list: RateList | null | undefined, d: Frac, to: string): number | null {
	const t = perUnit(list, to);
	if (!t) return null;
	return Number(roundDiv(d[0] * t[1] * 10n ** BigInt(minorUnits(to)), d[1] * t[0]));
}

/**
 * Converts an amount spent on some day, exactly as the server: its dinar
 * value at its day's list (dayList; not needed for dinars), shown in
 * another currency at today's (todayList; not needed to show dinars). An
 * amount already in to stays as it is; null when a rate is missing.
 */
export function convertOn(
	dayList: RateList | null | undefined,
	todayList: RateList | null | undefined,
	minor: number,
	from: string,
	to: string
): number | null {
	if (from === to) return minor;
	const d = dinars(dayList, minor, from);
	return d && fromDinars(todayList, d, to);
}

/** The note on a sum shown in to (see sumOn, sumConverted). */
export function rateNote(to: string): string {
	return to === 'RSD'
		? '* Iznosi u stranim valutama preračunati su po srednjem kursu NBS na dan svakog troška.'
		: `* Iznosi su preračunati u dinare po srednjem kursu NBS na dan svakog troška, a u ${to} po današnjem.`;
}

/** Amounts in several currencies, added up in one. */
export interface SumIn {
	/** The sum of those that could be converted; null when none could. */
	main: { amount: number; currency: string; converted: boolean } | null;
	/** The others, each as text in its own currency. */
	rest: string[];
	/** Some list it needs is still loading (sumOn): the sum isn't ready. */
	loading?: boolean;
}

/**
 * Adds up amounts (currency, minor units, day) in to: those in another
 * currency by their dinar value at their own day's list (see listOn),
 * added up exactly and shown in to at today's, rounded once.
 */
export function sumOn(amounts: Iterable<[string, number, string]>, to: string): SumIn {
	let sum = 0;
	let any = false;
	let loading = false;
	let acc: Frac | null = null;
	const others = new Map<string, number>();
	const rest = new Map<string, number>();
	for (const [cur, minor, day] of amounts) {
		if (cur === to) {
			sum += minor;
			any = true;
			continue;
		}

		const list = cur === 'RSD' ? null : listOn(day);
		if (list === undefined) {
			loading = true;
			continue;
		}
		const d = dinars(list, minor, cur);
		if (!d) {
			rest.set(cur, (rest.get(cur) ?? 0) + minor);
			continue;
		}
		acc = acc ? addFrac(acc, d) : d;
		others.set(cur, (others.get(cur) ?? 0) + minor);
	}

	let converted = false;
	if (acc) {
		const v = fromDinars(rates.list, acc, to);
		if (v === null) for (const [cur, minor] of others) rest.set(cur, (rest.get(cur) ?? 0) + minor);
		else {
			sum += v;
			any = converted = true;
		}
	}

	return {
		main: any ? { amount: sum, currency: to, converted } : null,
		rest: [...rest].map(([cur, minor]) => money(minor, cur)),
		loading
	};
}

/** Adds up amounts (currency, minor units) in to, converting with list. */
export function sumIn(list: RateList | null, amounts: Iterable<[string, number]>, to: string): SumIn {
	let sum = 0;
	let any = false;
	let converted = false;
	const rest: string[] = [];
	for (const [cur, minor] of amounts) {
		const v = convert(list, minor, cur, to);
		if (v === null) rest.push(money(minor, cur));
		else {
			sum += v;
			any = true;
			converted ||= cur !== to;
		}
	}

	return { main: any ? { amount: sum, currency: to, converted } : null, rest };
}

/** Which of a list's sums (lib/types Sum) to add up. */
export type SumField = 'total' | 'matched_total' | 'portion';

/**
 * Adds up a list's sums per currency in to, as the server converted them
 * (each row at its own day's rate, Sum.in); a currency the server didn't
 * convert to follows in its own. portion falls back to the total, and
 * matched_total to 0, where a sum has none.
 */
export function sumConverted(
	sums: {
		currency: string;
		total: number;
		matched_total?: number;
		portion?: number;
		in?: { currency: string; total: number; matched_total?: number; portion?: number }[];
	}[],
	field: SumField,
	to: string
): SumIn {
	const pick = (s: { total: number; matched_total?: number; portion?: number }) =>
		field === 'total' ? s.total : field === 'portion' ? (s.portion ?? s.total) : (s.matched_total ?? 0);

	let sum = 0;
	let any = false;
	let converted = false;
	const rest: string[] = [];
	for (const s of sums) {
		const c = s.currency === to ? s : s.in?.find((x) => x.currency === to);
		if (!c) rest.push(money(pick(s), s.currency));
		else {
			sum += pick(c);
			any = true;
			converted ||= s.currency !== to;
		}
	}

	return { main: any ? { amount: sum, currency: to, converted } : null, rest };
}

/** Whether the list has a rate for currency (RSD always has one). */
export function hasRate(list: RateList | null, currency: string): boolean {
	return currency === 'RSD' || !!list?.rates.some((r) => r.currency === currency);
}

/**
 * The currency amounts are shown in: the one the user chose while there's a
 * rate for it, RSD otherwise (as the server's reports do).
 */
export function displayCurrency(list: RateList | null, chosen: string | undefined): string {
	return chosen && hasRate(list, chosen) ? chosen : 'RSD';
}

/**
 * The currency to show amounts in: the secondary one while the switch is
 * on and it has a rate, else the display currency (itself RSD without a
 * rate).
 */
export function pickCurrency(
	list: RateList | null,
	primary: string | undefined,
	secondary: string | undefined,
	onSecondary: boolean
): string {
	if (onSecondary && secondary && hasRate(list, secondary)) return secondary;
	return displayCurrency(list, primary);
}
