// A household's budget: the API's types, and splitting it between
// category groups with sliders that always add up to the whole.

/** All of a budget, in basis points. */
export const WHOLE = 10000;

export interface BudgetShare {
	group_id: string;
	share: number;
	/** Kept put while the others are moved. */
	locked?: boolean;
}

export interface BudgetGroup {
	id: string;
	name: string;
	/** The default group it stands for; 13 is Ostalo, 0 the household's own. */
	code: number;
	share: number;
	allotted: number;
	spent: number;
	locked: boolean;
}

export interface BudgetOverview {
	budget: { amount: number; currency: string; start_day: number; advanced: boolean; updated_at: string } | null;
	period: { from: string; to: string };
	days_left: number;
	currency: string;
	spent: number;
	remaining: number;
	groups: BudgetGroup[];
	suggested: BudgetShare[];
	proposed: number;
}

/**
 * Splits total (an integer) by weights into whole parts adding up to it
 * exactly: largest remainder first, as the server's models.Apportion. All
 * weights zero give equal parts.
 */
export function apportion(total: number, weights: number[]): number[] {
	if (!weights.length) return [];
	const w = weights.map((x) => Math.max(x, 0));
	const sum = w.reduce((a, b) => a + b, 0);
	const even = sum === 0;
	const base = even ? w.map(() => 1) : w;
	const baseSum = even ? w.length : sum;

	const exact = base.map((x) => (total * x) / baseSum);
	const out = exact.map(Math.floor);
	let left = total - out.reduce((a, b) => a + b, 0);
	const order = exact.map((x, i) => ({ i, r: x - Math.floor(x) })).sort((a, b) => b.r - a.r || a.i - b.i);
	for (const { i } of order) {
		if (left <= 0) break;
		out[i]++;
		left--;
	}

	return out;
}

/**
 * Sets one group's share and gives the rest to the other unlocked groups
 * in proportion to what they had (equally when they had none), so the
 * split still adds up to WHOLE. Locked groups keep theirs, so the share
 * can't go past what they leave; with no other group free to give way,
 * nothing moves.
 */
export function rebalance(shares: number[], index: number, value: number, locked: boolean[] = []): number[] {
	if (shares.length <= 1) return shares.map(() => WHOLE);

	const free = shares.map((_, i) => i !== index && !locked[i]);
	if (!free.some(Boolean)) return [...shares];

	const fixed = shares.reduce((a, s, i) => (i !== index && locked[i] ? a + s : a), 0);
	const v = Math.min(Math.max(Math.round(value), 0), WHOLE - fixed);
	const rest = apportion(
		WHOLE - fixed - v,
		shares.filter((_, i) => free[i])
	);
	let k = 0;

	return shares.map((s, i) => (i === index ? v : free[i] ? rest[k++] : s));
}

/** A budget's amounts by group: total split by shares, adding up exactly. */
export function allot(total: number, shares: number[]): number[] {
	return shares.some((s) => s > 0) ? apportion(total, shares) : shares.map(() => 0);
}

/** "12,5 %" for 1250 basis points. */
export function percent(share: number): string {
	return `${(share / 100).toLocaleString('sr-Latn-RS', { maximumFractionDigits: 1 })} %`;
}

/** An amount in minor units as typed into an input: "80000" or "80000,50". */
export function amountText(minor: number): string {
	if (!minor) return '';
	return minor % 100 === 0 ? String(minor / 100) : (minor / 100).toFixed(2).replace('.', ',');
}

const short = new Intl.DateTimeFormat('sr-Latn-RS', { day: 'numeric', month: 'short', timeZone: 'UTC' });

/** "15. dec – 14. jan" for a period's YYYY-MM-DD days. */
export function periodText(from: string, to: string): string {
	return `${short.format(new Date(from + 'T00:00:00Z'))} – ${short.format(new Date(to + 'T00:00:00Z'))}`;
}

export type MeterLevel = 'ok' | 'warn' | 'high' | 'over';

/**
 * How full a budget is, for its meter's colour: green up to 75 %, yellow
 * to 90 %, red below the cap, and overdrawn at it or past it.
 */
export function meterLevel(spent: number, amount: number): MeterLevel {
	if (amount <= 0) return 'ok';
	const used = spent / amount;
	if (used >= 1) return 'over';
	if (used >= 0.9) return 'high';
	if (used >= 0.75) return 'warn';
	return 'ok';
}
