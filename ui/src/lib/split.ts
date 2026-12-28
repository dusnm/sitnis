// Splitting a bill among household members (PUT /expenses/{id}/split). The
// server is the authority; this previews what it will store, the same way:
// parts spread by largest remainder, the owner first, then by user ID.

import { count } from './format';
import type { SplitMode } from './types';

/** What percentages add up to, in basis points. */
export const PERCENT_TOTAL = 10000;

export const MIN_PARTS = 2;
export const MAX_PARTS = 20;

/** The modes, in the dialog's order. */
export const splitModes: { mode: SplitMode; label: string; short: string }[] = [
	{ mode: 'equal', label: 'Jednako', short: 'Jednako' },
	{ mode: 'percent', label: 'Procenti', short: 'Procenti' },
	{ mode: 'amounts', label: 'Iznosi', short: 'Iznosi' },
	{ mode: 'items', label: 'Po stavkama', short: 'Stavke' }
];

/** "jednako", "po procentima", "po iznosima", "po stavkama": how a split was made. */
export function modeLabel(mode: SplitMode): string {
	return mode === 'equal' ? 'jednako' : mode === 'percent' ? 'po procentima' : mode === 'items' ? 'po stavkama' : 'po iznosima';
}

/** Who had a line of a bill split by items: shared equally, one member's, or by pieces (thousandths, by member). */
export type LineChoice = { kind: 'shared' } | { kind: 'one'; user: string } | { kind: 'pieces'; pieces: Record<string, number> };

/** What a line's choice gives each of members (in split order): the weights the server spreads it by. */
export function lineWeights(choice: LineChoice, members: string[]): { user: string; weight: number }[] {
	if (choice.kind === 'one') return members.includes(choice.user) ? [{ user: choice.user, weight: 1 }] : [];
	if (choice.kind === 'pieces') return members.flatMap((u) => ((choice.pieces[u] ?? 0) > 0 ? [{ user: u, weight: choice.pieces[u] }] : []));

	return members.map((u) => ({ user: u, weight: 1 }));
}

/** A line's amount spread by weights as the server spreads it: on its size, with its sign. */
export function lineAmounts(amount: number, weights: number[]): number[] {
	return amount < 0 ? amounts(-amount, weights).map((a) => (a === 0 ? 0 : -a)) : amounts(amount, weights);
}

/** Each member's part of a bill split by items: the sum of their lines (amount is each line's household part). */
export function itemTotals(lines: { amount: number; choice: LineChoice }[], owner: string, members: string[]): Map<string, number> {
	const order = splitOrder(owner, members);
	const out = new Map(order.map((u) => [u, 0]));
	for (const l of lines) {
		const ws = lineWeights(l.choice, order);
		lineAmounts(
			l.amount,
			ws.map((w) => w.weight)
		).forEach((a, i) => out.set(ws[i].user, (out.get(ws[i].user) ?? 0) + a));
	}

	return out;
}

/** Whether a line's pieces add up to what the household had of it (quantity, thousandths); other choices always do. */
export function piecesDone(choice: LineChoice, quantity: number, members: string[]): boolean {
	if (choice.kind !== 'pieces') return true;

	return members.reduce((s, u) => s + (choice.pieces[u] ?? 0), 0) === quantity;
}

/**
 * A stored line split read back as a choice: one member, every member
 * equally (shared), or pieces. Equal weights among some members only are
 * pieces of what the household had (quantity) when they divide it in
 * whole ones, else shared.
 */
export function choiceOf(parts: { user_id: string; value: number }[] | undefined, members: string[], quantity: number): LineChoice {
	if (!parts?.length) return { kind: 'shared' };
	if (parts.length === 1) return { kind: 'one', user: parts[0].user_id };

	const equal = parts.every((p) => p.value === parts[0].value);
	if (equal && parts.length === members.length && parts.every((p) => members.includes(p.user_id))) return { kind: 'shared' };
	if (equal) {
		const each = quantity / parts.length;
		if (Number.isInteger(each / 1000)) return { kind: 'pieces', pieces: Object.fromEntries(parts.map((p) => [p.user_id, each])) };

		return { kind: 'shared' };
	}

	return { kind: 'pieces', pieces: Object.fromEntries(parts.map((p) => [p.user_id, p.value])) };
}

/**
 * Divides total (positive, minor units) in proportion to weights by
 * largest remainder: each part rounded down, the units left over to the
 * largest remainders, ties to the earlier weight. The parts add up to total.
 */
export function amounts(total: number, weights: number[]): number[] {
	const out = weights.map(() => 0);
	const sum = weights.reduce((a, w) => a + BigInt(w), 0n);
	if (weights.length === 0 || total <= 0 || sum <= 0n) return out;

	const t = BigInt(total);
	const rems: bigint[] = [];
	let given = 0;
	weights.forEach((w, i) => {
		const p = t * BigInt(w);
		out[i] = Number(p / sum);
		rems[i] = p % sum;
		given += out[i];
	});

	const order = weights.map((_, i) => i).sort((a, b) => (rems[b] > rems[a] ? 1 : rems[b] < rems[a] ? -1 : a - b));
	for (let k = 0; given < total; k++) {
		out[order[k % order.length]]++;
		given++;
	}

	return out;
}

/** Sorts member IDs the way the server spreads amounts: the owner first, then by ID. */
export function splitOrder(owner: string, ids: string[]): string[] {
	return [...ids].sort((a, b) => (a === owner ? -1 : b === owner ? 1 : a < b ? -1 : a > b ? 1 : 0));
}

/** Basis points from "25", "33,33" or "33.33"; null when it isn't a percentage. */
export function parsePercent(s: string): number | null {
	const t = s.trim().replace(/\s|%/g, '').replace(',', '.');
	if (!/^\d+(\.\d{1,2})?$/.test(t)) return null;

	return Math.round(Number(t) * 100);
}

/** "33,33" from basis points, without trailing zeros ("25", "12,5"). */
export function formatPercent(bp: number): string {
	return (bp / 100).toLocaleString('sr-Latn', {
		maximumFractionDigits: 2,
		useGrouping: false
	});
}

/**
 * How far values are from adding up: what's left to give (negative when
 * there's too much), for percent (basis points) and amounts (minor units);
 * 0 for an equal split.
 */
export function remaining(mode: SplitMode, total: number, values: number[]): number {
	if (mode === 'equal') return 0;
	const sum = values.reduce((a, v) => a + v, 0);

	return (mode === 'percent' ? PERCENT_TOTAL : total) - sum;
}

/** Whether a split by mode with these values can be saved. */
export function valid(mode: SplitMode, total: number, values: number[]): boolean {
	if (values.length < MIN_PARTS || values.length > MAX_PARTS || total <= 0) return false;
	if (mode === 'equal') return true;

	return values.every((v) => Number.isInteger(v) && v > 0) && remaining(mode, total, values) === 0;
}

/** "Raspodeljeno jednako na 3 člana". */
export function splitSummary(mode: SplitMode, members: number): string {
	return `Raspodeljeno ${modeLabel(mode)} na ${count(members, 'člana', 'člana', 'članova')}`;
}

/** The weights to send for each value of mode: 1 each for an equal split. */
export function weights(mode: SplitMode, values: number[]): number[] {
	return mode === 'equal' ? values.map(() => 1) : values;
}

/**
 * Rebalances a split as it's edited. Locked members (those whose value was
 * typed) keep theirs; what's left of target is spread evenly over the
 * others, none below 0. When no one is left to take the rest, everyone but
 * keep (the member just edited) is unlocked first, so the chain starts again.
 */
export function rebalance(
	target: number,
	values: (number | null)[],
	locked: boolean[],
	keep = -1
): { values: number[]; locked: boolean[] } {
	let locks = [...locked];
	if (locks.every((l) => l)) locks = locks.map((_, i) => i === keep);

	const fixed = values.reduce<number>((s, v, i) => (locks[i] ? s + (v ?? 0) : s), 0);
	const open = locks.flatMap((l, i) => (l ? [] : [i]));
	const shares = amounts(Math.max(0, target - fixed), open.map(() => 1));
	const out = values.map((v) => v ?? 0);
	open.forEach((i, k) => (out[i] = shares[k]));

	return { values: out, locked: locks };
}
