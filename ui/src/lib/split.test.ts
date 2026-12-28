import { describe, expect, it } from 'vitest';
import { amounts, choiceOf, formatPercent, itemTotals, lineAmounts, parsePercent, piecesDone, rebalance, remaining, splitOrder, splitSummary, valid } from './split';

describe('amounts', () => {
	it('matches the server', () => {
		expect(amounts(300000, [1, 1, 1])).toEqual([100000, 100000, 100000]);
		expect(amounts(100, [1, 1, 1])).toEqual([34, 33, 33]);
		expect(amounts(200, [1, 1, 1])).toEqual([67, 67, 66]);
		expect(amounts(100, [3334, 3333, 3333])).toEqual([34, 33, 33]);
		expect(amounts(1001, [600, 300, 100])).toEqual([601, 300, 100]);
		expect(amounts(9_000_000_000_000, [9_000_000_000_000 - 1, 1])).toEqual([9_000_000_000_000 - 1, 1]);
	});

	it('adds up to the total', () => {
		for (const total of [1, 7, 99, 100000, 123457]) {
			const parts = amounts(total, [3, 5, 7, 11]);
			expect(parts.reduce((a, b) => a + b, 0)).toBe(total);
		}
	});

	it('gives nothing of nothing', () => {
		expect(amounts(0, [1, 1])).toEqual([0, 0]);
		expect(amounts(100, [])).toEqual([]);
	});
});

describe('splitOrder', () => {
	it('puts the owner first, then by ID', () => {
		expect(splitOrder('b', ['c', 'a', 'b'])).toEqual(['b', 'a', 'c']);
	});
});

describe('percentages', () => {
	it('reads and writes basis points', () => {
		expect(parsePercent('25')).toBe(2500);
		expect(parsePercent('33,33')).toBe(3333);
		expect(parsePercent('12.5 %')).toBe(1250);
		expect(parsePercent('1,234')).toBeNull();
		expect(parsePercent('x')).toBeNull();
		expect(formatPercent(3333)).toBe('33,33');
		expect(formatPercent(2500)).toBe('25');
		expect(formatPercent(1250)).toBe('12,5');
	});
});

describe('valid', () => {
	it('needs two members and values that add up', () => {
		expect(valid('equal', 100, [1, 1])).toBe(true);
		expect(valid('equal', 100, [1])).toBe(false);
		expect(valid('equal', -100, [1, 1])).toBe(false);
		expect(valid('percent', 100, [5000, 5000])).toBe(true);
		expect(valid('percent', 100, [5000, 4000])).toBe(false);
		expect(valid('amounts', 100, [60, 40])).toBe(true);
		expect(valid('amounts', 100, [100, 0])).toBe(false);
		expect(remaining('amounts', 100, [60, 30])).toBe(10);
		expect(remaining('percent', 100, [6000, 5000])).toBe(-1000);
	});
});

describe('splitSummary', () => {
	it('names the mode and the members', () => {
		expect(splitSummary('equal', 3)).toBe('Raspodeljeno jednako na 3 člana');
		expect(splitSummary('percent', 5)).toBe('Raspodeljeno po procentima na 5 članova');
	});
});

describe('rebalance', () => {
	it('spreads the rest over members not yet changed', () => {
		// 40.000 RSD among Alice, Bob and Mark; Alice sets hers to 10.000.
		let r = rebalance(4000000, [1000000, 1333333, 1333333], [true, false, false], 0);
		expect(r.values).toEqual([1000000, 1500000, 1500000]);

		// Then Bob's to 5.000: Mark takes the rest.
		r = rebalance(4000000, [1000000, 500000, 1500000], [true, true, false], 1);
		expect(r.values).toEqual([1000000, 500000, 2500000]);

		// Alice changes hers again; Bob stays, Mark takes the rest.
		r = rebalance(4000000, [2000000, 500000, 2500000], r.locked, 0);
		expect(r.values).toEqual([2000000, 500000, 1500000]);
		expect(r.locked).toEqual([true, true, false]);
	});

	it('starts the chain again when everyone is locked', () => {
		const r = rebalance(4000000, [2000000, 500000, 1000000], [true, true, true], 2);
		expect(r.values).toEqual([1500000, 1500000, 1000000]);
		expect(r.locked).toEqual([false, false, true]);
	});

	it('gives the others nothing when the locked ones take it all', () => {
		expect(rebalance(10000, [12000, 0, 0], [true, false, false], 0).values).toEqual([12000, 0, 0]);
		expect(rebalance(10000, [null, 0, 0], [true, false, false], 0).values).toEqual([0, 5000, 5000]);
	});

	it('spreads evenly without locks', () => {
		expect(rebalance(10000, [0, 0, 0], [false, false, false]).values).toEqual([3334, 3333, 3333]);
	});
});

describe('by items', () => {
	const owner = 'a';
	const members = ['a', 'b', 'c'];

	it('spreads lines like the server: pieces, one member, shared, a discount', () => {
		const totals = itemTotals(
			[
				{ amount: 54000, choice: { kind: 'pieces', pieces: { a: 2000, b: 1000 } } },
				{ amount: 90000, choice: { kind: 'one', user: 'b' } },
				{ amount: 30000, choice: { kind: 'shared' } },
				{ amount: -3000, choice: { kind: 'one', user: 'c' } },
				{ amount: 25000, choice: { kind: 'one', user: 'c' } }
			],
			owner,
			members
		);
		expect([...totals]).toEqual([
			['a', 46000],
			['b', 118000],
			['c', 32000]
		]);
		expect(lineAmounts(-100, [1, 1, 1])).toEqual([-34, -33, -33]);
	});

	it('knows when pieces add up', () => {
		expect(piecesDone({ kind: 'pieces', pieces: { a: 2000 } }, 3000, members)).toBe(false);
		expect(piecesDone({ kind: 'pieces', pieces: { a: 2000, b: 1000 } }, 3000, members)).toBe(true);
		expect(piecesDone({ kind: 'shared' }, 3000, members)).toBe(true);
	});

	it('reads a stored line back', () => {
		expect(choiceOf(undefined, members, 1000)).toEqual({ kind: 'shared' });
		expect(choiceOf([{ user_id: 'b', value: 1 }], members, 1000)).toEqual({ kind: 'one', user: 'b' });
		expect(
			choiceOf(
				members.map((u) => ({ user_id: u, value: 1 })),
				members,
				1000
			)
		).toEqual({ kind: 'shared' });
		expect(
			choiceOf(
				[
					{ user_id: 'a', value: 2000 },
					{ user_id: 'b', value: 1000 }
				],
				members,
				3000
			)
		).toEqual({ kind: 'pieces', pieces: { a: 2000, b: 1000 } });
		// 1 each of 2 Mojitos, stored as equal weights.
		expect(
			choiceOf(
				[
					{ user_id: 'a', value: 1 },
					{ user_id: 'b', value: 1 }
				],
				members,
				2000
			)
		).toEqual({ kind: 'pieces', pieces: { a: 1000, b: 1000 } });
	});
});
