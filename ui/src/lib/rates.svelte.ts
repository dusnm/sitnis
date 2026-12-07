// Today's NBS official middle exchange rates, as the server converts with
// them (GET /exchange-rates), and exact conversion between currencies.

import { get } from './api';
import { minorUnits, money } from './format';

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

const today = () => new Date().toDateString();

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
}

const SCALE = 6;

/** "117.65" → 117650000n (×10^6); rates have at most 6 decimals. */
function scaled(decimal: string): bigint {
	const m = /^(\d+)(?:\.(\d{1,6}))?$/.exec(decimal);
	if (!m) throw new Error(`bad rate ${decimal}`);
	return BigInt(m[1] + (m[2] ?? '').padEnd(SCALE, '0'));
}

/** Dinars per one major unit of currency, as a fraction n/d (×10^6). */
function perUnit(list: RateList, currency: string): [bigint, bigint] | null {
	if (currency === 'RSD') return [10n ** BigInt(SCALE), 1n];
	const r = list.rates.find((x) => x.currency === currency);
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

/** Amounts in several currencies, added up in one. */
export interface SumIn {
	/** The sum of those that could be converted; null when none could. */
	main: { amount: number; currency: string; converted: boolean } | null;
	/** The others, each as text in its own currency. */
	rest: string[];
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
