// What people outside the household had of a bill and paid back (a bar
// tab with friends, PUT /expenses/{id}/outside): it isn't the household's
// spending. The server is the authority; this previews what it stores, the
// same way.

import { parseMoney } from './format';
import type { Expense, Item } from './types';

/** The household's part of a bill: its total less what others had. */
export function own(e: Pick<Expense, 'total' | 'outside'>): number {
	return e.total - (e.outside ?? 0);
}

/** Whether others can have a part of the bill: one paid at once, not a refund. */
export function canMarkOutside(e: Pick<Expense, 'total' | 'plan'>): boolean {
	return e.total > 0 && !e.plan;
}

/**
 * The part of a line of total for outside of its quantity (both in
 * thousandths), rounded half away from zero as the server rounds it: all
 * of it is exactly total, none of it 0.
 */
export function outsideLine(total: number, quantity: number, outside: number): number {
	if (quantity <= 0 || outside <= 0) return 0;
	if (outside >= quantity) return total;

	const n = BigInt(total) * BigInt(outside);
	const q = BigInt(quantity);
	let r = n / q;
	const m = n % q;
	if ((m < 0n ? -m : m) * 2n >= q) r += n < 0n ? -1n : 1n;

	return Number(r);
}

/** A line the household counts in whole pieces (2 of 6); weighed goods are all or nothing. */
export function countable(quantity: number): boolean {
	return quantity >= 1000 && quantity % 1000 === 0;
}

/** The household's part of a line: what others didn't have. */
export function ownLine(it: Pick<Item, 'total' | 'outside_total'>): number {
	return it.total - (it.outside_total ?? 0);
}

/**
 * What others had in all, for how much of each line was the household's
 * (ours, by item ID, in thousandths; a line not in it was all theirs).
 */
export function outsideSum(items: Pick<Item, 'id' | 'quantity_milli' | 'total'>[], ours: Map<string, number>): number {
	return items.reduce((sum, it) => sum + outsideLine(it.total, it.quantity_milli, it.quantity_milli - (ours.get(it.id) ?? 0)), 0);
}

/**
 * What others had of e: the sum over its lines for how much of each was
 * the household's (ours), or for a bill without items the amount typed
 * (empty for none); null when that can't be read.
 */
export function outsideOf(e: { items: Pick<Item, 'id' | 'quantity_milli' | 'total'>[] }, ours: Map<string, number>, typed: string): number | null {
	if (e.items.length) return outsideSum(e.items, ours);

	return typed.trim() === '' ? 0 : parseMoney(typed);
}

/** How much of each line was the household's, as stored: all of it unless others had some. */
export function oursOf(e: { items: Pick<Item, 'id' | 'quantity_milli' | 'outside_quantity_milli'>[] }): Map<string, number> {
	return new Map(e.items.map((it) => [it.id, it.quantity_milli - (it.outside_quantity_milli ?? 0)]));
}

/**
 * The lines that are the household's to divide among its members, with
 * how much of each it had (quantity, thousandths) and its part of the
 * total: of how much of each was ours (all of a line not in it).
 */
export function householdLines<T extends Pick<Item, 'id' | 'quantity_milli' | 'total'>>(
	items: T[],
	ours: Map<string, number>
): { item: T; quantity: number; amount: number }[] {
	return items.flatMap((item) => {
		const quantity = ours.get(item.id) ?? item.quantity_milli;
		const amount = item.total - outsideLine(item.total, item.quantity_milli, item.quantity_milli - quantity);

		return amount === 0 ? [] : [{ item, quantity, amount }];
	});
}
