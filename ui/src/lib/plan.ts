// Paying an expense in installments (PUT /expenses/{id}/plan). The server
// is the authority; this previews what it will store, the same way (see
// pkg/plan): amounts spread by largest remainder, typed ones kept, the
// fee spread equally, monthly dates on the same day of the month or the
// month's last day.

import { count, money } from './format';
import { amounts } from './split';
import type { Obligation, Plan, PlanMethod } from './types';

export const MIN_INSTALLMENTS = 1;
export const MAX_INSTALLMENTS = 36;

/** The most a cheque is usually written for: 5.000 RSD, in para. */
export const CHEQUE_LIMIT = 500000;

/** The methods, in the dialog's order. */
export const planMethods: { method: PlanMethod; label: string }[] = [
	{ method: 'card', label: 'Kartica na rate' },
	{ method: 'cheques', label: 'Čekovi' },
	{ method: 'deferred', label: 'Odloženo' },
	{ method: 'other', label: 'Drugo' }
];

/** "Kartica na rate", "Čekovi", "Odloženo plaćanje", "Drugi plan plaćanja". */
export function methodLabel(method: PlanMethod): string {
	switch (method) {
		case 'card':
			return 'Kartica na rate';
		case 'cheques':
			return 'Čekovi';
		case 'deferred':
			return 'Odloženo plaćanje';
		default:
			return 'Drugi plan plaćanja';
	}
}

/** What one installment is called: "ček" for cheques, "rata" otherwise. */
export const installmentWord = (method: PlanMethod) => (method === 'cheques' ? 'ček' : 'rata');

const pad = (n: number) => String(n).padStart(2, '0');

/**
 * count dates ("2027-01-31") a month apart from first, on the same day of
 * the month, clamped to the month's last day: 31 Jan, 28 Feb, 31 Mar.
 */
export function monthly(first: string, n: number): string[] {
	const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(first);
	if (!m) return [];
	const [y, mo, d] = [+m[1], +m[2] - 1, +m[3]];
	const out: string[] = [];
	for (let k = 0; k < n; k++) {
		const month = new Date(Date.UTC(y, mo + k, 1));
		const last = new Date(Date.UTC(month.getUTCFullYear(), month.getUTCMonth() + 1, 0)).getUTCDate();
		out.push(`${month.getUTCFullYear()}-${pad(month.getUTCMonth() + 1)}-${pad(Math.min(d, last))}`);
	}

	return out;
}

/**
 * The installments' amounts and fees: total spread by weights (typed
 * amounts, or 1 each), fee equally, the earlier ones taking the odd para.
 */
export function schedule(total: number, fee: number, weights: number[]): { amounts: number[]; fees: number[] } {
	return {
		amounts: amounts(total, weights),
		fees: amounts(
			fee,
			weights.map(() => 1)
		)
	};
}

/** Whether a cheque plan in dinars has a cheque above CHEQUE_LIMIT, fee included. */
export function overChequeLimit(method: PlanMethod, currency: string, amts: number[], fees: number[]): boolean {
	return method === 'cheques' && currency === 'RSD' && amts.some((a, i) => a + (fees[i] ?? 0) > CHEQUE_LIMIT);
}

/** Whether a plan's typed amounts can be saved: all of them positive and adding up to total. */
export function validAmounts(total: number, values: number[]): boolean {
	return (
		values.length >= MIN_INSTALLMENTS &&
		values.length <= MAX_INSTALLMENTS &&
		values.every((v) => Number.isInteger(v) && v > 0) &&
		values.reduce((a, v) => a + v, 0) === total
	);
}

/** Today in Belgrade, "2026-12-14": the day installments fall due by. */
export function belgradeToday(now = new Date()): string {
	return new Intl.DateTimeFormat('en-CA', {
		year: 'numeric',
		month: '2-digit',
		day: '2-digit',
		timeZone: 'Europe/Belgrade'
	}).format(now);
}

/** "Kartica na rate · 3 od 12 plaćeno · još 45.450,00 RSD", or "… · sve plaćeno". */
export function planSummary(p: Plan, currency: string): string {
	const paid = `${p.paid_count} od ${p.installments.length} plaćeno`;
	const left = p.remaining > 0 ? `još ${money(p.remaining, currency)}` : 'sve plaćeno';

	return [methodLabel(p.method), paid, left].join(' · ');
}

/** "na rate 3/12" or "čekovi 3/12": a list's badge for a planned expense. */
export function planBadge(p: Plan): string {
	const what = p.method === 'cheques' ? 'čekovi' : p.method === 'deferred' ? 'odloženo' : 'na rate';

	return `${what} ${p.paid_count}/${p.installments.length}`;
}

/** "rata 3 od 12", "ček 2 od 6". */
export const installmentLabel = (method: PlanMethod, n: number, of: number) => `${installmentWord(method)} ${n} od ${of}`;

/** "12 rata", "3 čeka": how many installments. */
export function installmentCount(method: PlanMethod, n: number): string {
	return method === 'cheques' ? count(n, 'ček', 'čeka', 'čekova') : count(n, 'rata', 'rate', 'rata');
}

/** Open installments grouped by the month they fall due ("2027-01"), soonest first, with each month's total by currency. */
export function byMonth(list: Obligation[]): { month: string; items: Obligation[]; totals: Map<string, number> }[] {
	const out: { month: string; items: Obligation[]; totals: Map<string, number> }[] = [];
	for (const o of list) {
		const month = o.due_on.slice(0, 7);
		let g = out.at(-1);
		if (!g || g.month !== month) {
			g = { month, items: [], totals: new Map() };
			out.push(g);
		}

		g.items.push(o);
		g.totals.set(o.currency, (g.totals.get(o.currency) ?? 0) + o.amount + o.fee);
	}

	return out;
}

/** Obaveze's tabs: installments by kind, and subscriptions. */
export type ObligationTab = 'kartica' | 'cekovi' | 'pretplate' | 'drugo';

export const obligationTabs: { tab: ObligationTab; label: string }[] = [
	{ tab: 'kartica', label: 'Rate na karticu' },
	{ tab: 'cekovi', label: 'Čekovi' },
	{ tab: 'pretplate', label: 'Pretplate' },
	{ tab: 'drugo', label: 'Drugo' }
];

/** The tab an installment's method is listed under; deferred and other payments go to Drugo. */
export function tabOf(method: PlanMethod): ObligationTab {
	return method === 'card' ? 'kartica' : method === 'cheques' ? 'cekovi' : 'drugo';
}

/**
 * By currency, the largest left first: what's due this month (by the end
 * of the month of today, so an uncashed cheque from before counts) and
 * all that's left, of the installments given: the server's sums, for one
 * tab.
 */
export function sumsByKind(list: Obligation[], today: string): { currency: string; thisMonth: number; remaining: number }[] {
	const end = `${today.slice(0, 7)}-31`;
	const sums = new Map<string, { currency: string; thisMonth: number; remaining: number }>();
	for (const o of list) {
		let s = sums.get(o.currency);
		if (!s) {
			s = { currency: o.currency, thisMonth: 0, remaining: 0 };
			sums.set(o.currency, s);
		}

		s.remaining += o.amount + o.fee;
		if (o.due_on <= end) s.thisMonth += o.amount + o.fee;
	}

	return [...sums.values()].sort((a, b) => b.remaining - a.remaining);
}
