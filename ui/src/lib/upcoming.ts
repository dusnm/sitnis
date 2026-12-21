// What's still to pay this month, one line per charge: the open
// installments of payment plans and the active subscriptions' charges,
// from GET /obligations. They add up to its sums' this_month.

import { installmentLabel } from '#lib/plan.ts';
import type { Obligations } from '#lib/types.ts';

export interface Upcoming {
	key: string;
	/** "2026-12-24". */
	date: string;
	/** The merchant, or the subscription's name. */
	title: string;
	/** "Rata 3 od 6", "Pretplata". */
	detail: string;
	/** A cheque that was due before today and hasn't been cashed. */
	uncashed: boolean;
	/** In minor units, the fee included. */
	amount: number;
	fee: number;
	currency: string;
	href: string;
}

/** The last day of today's month: "2026-12-31". */
export function monthEnd(today: string): string {
	const [y, m] = today.split('-').map(Number) as [number, number];
	return new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10);
}

function addDays(date: string, days: number): string {
	const d = new Date(`${date}T00:00:00Z`);
	d.setUTCDate(d.getUTCDate() + days);
	return d.toISOString().slice(0, 10);
}

/**
 * Every charge from today to the end of the month, soonest first: the
 * installments (the server lists only open ones: due today or later, and
 * uncashed cheques) and each active subscription's charges from its next
 * one. A weekly subscription may charge several times; any other at most
 * once, since its next charge after this one is a month or more later.
 * today is a date in Belgrade.
 */
export function upcoming(o: Obligations, today: string): Upcoming[] {
	const end = monthEnd(today);
	const out: Upcoming[] = [];

	for (const x of o.installments) {
		if (x.due_on > end) continue;
		out.push({
			key: `${x.expense_id}-${x.n}`,
			date: x.due_on,
			title: x.merchant,
			detail: installmentLabel(x.method, x.n, x.count),
			uncashed: x.uncashed,
			amount: x.amount + x.fee,
			fee: x.fee,
			currency: x.currency,
			href: `/expenses/${x.expense_id}`
		});
	}

	for (const s of o.subscriptions) {
		if (s.cancelled_at) continue;
		// As the server's InMonth: at most six charges.
		let date = s.next_due_on;
		for (let i = 0; date <= end && i < 6; i++) {
			out.push({
				key: `${s.id}-${date}`,
				date,
				title: s.name,
				detail: 'Pretplata',
				uncashed: false,
				amount: s.amount,
				fee: 0,
				currency: s.currency,
				href: `/obligations/subscriptions/${s.id}`
			});
			if (s.period !== 'weekly') break;
			date = addDays(date, 7);
		}
	}

	return out.sort((a, b) => a.date.localeCompare(b.date) || a.title.localeCompare(b.title, 'sr'));
}
