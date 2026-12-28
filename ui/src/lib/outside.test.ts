import { describe, expect, it } from 'vitest';
import { canMarkOutside, countable, outsideLine, outsideOf, oursOf, outsideSum, own, ownLine } from './outside';

describe('outsideLine', () => {
	it('rounds as the server does', () => {
		expect(outsideLine(444000, 6000, 4000)).toBe(296000); // 4 of 6 Mojitos
		expect(outsideLine(444000, 6000, 6000)).toBe(444000);
		expect(outsideLine(444000, 6000, 0)).toBe(0);
		expect(outsideLine(100, 3000, 1000)).toBe(33);
		expect(outsideLine(100, 3000, 2000)).toBe(67);
		expect(outsideLine(5, 2000, 1000)).toBe(3);
		expect(outsideLine(-5, 2000, 1000)).toBe(-3);
		expect(outsideLine(100, 0, 0)).toBe(0);
	});
});

describe('outsideSum', () => {
	const items = [
		{ id: 'm', quantity_milli: 6000, total: 444000 },
		{ id: 'c', quantity_milli: 1000, total: 31000 },
		{ id: 'k', quantity_milli: 2418, total: 96700 }
	];

	it('sums what the household did not have', () => {
		// 2 Mojitos and the Coca-Cola were ours, the cheese all theirs.
		expect(outsideSum(items, new Map([['m', 2000], ['c', 1000]]))).toBe(296000 + 96700);
		expect(outsideSum(items, new Map(items.map((i) => [i.id, i.quantity_milli])))).toBe(0);
	});
});

describe('outsideOf and oursOf', () => {
	const items = [
		{ id: 'm', quantity_milli: 6000, total: 444000, outside_quantity_milli: 4000, outside_total: 296000 },
		{ id: 'c', quantity_milli: 1000, total: 31000 }
	];

	it('starts from what is stored and sums what others had', () => {
		const ours = oursOf({ items });
		expect([...ours]).toEqual([
			['m', 2000],
			['c', 1000]
		]);
		expect(outsideOf({ items }, ours, '')).toBe(296000);
	});

	it('reads the amount typed for a bill without items', () => {
		expect(outsideOf({ items: [] }, new Map(), '')).toBe(0);
		expect(outsideOf({ items: [] }, new Map(), '1.500,50')).toBe(150050);
		expect(outsideOf({ items: [] }, new Map(), 'puno')).toBeNull();
	});
});

describe('helpers', () => {
	it('counts whole pieces, weighs the rest', () => {
		expect(countable(6000)).toBe(true);
		expect(countable(1000)).toBe(true);
		expect(countable(2418)).toBe(false);
		expect(countable(500)).toBe(false);
	});

	it('takes what others had off the bill and the line', () => {
		expect(own({ total: 2192700, outside: 1800000 })).toBe(392700);
		expect(own({ total: 1000 })).toBe(1000);
		expect(ownLine({ total: 444000, outside_total: 296000 })).toBe(148000);
		expect(ownLine({ total: 31000 })).toBe(31000);
	});

	it('marks only bills paid at once', () => {
		expect(canMarkOutside({ total: 1000 })).toBe(true);
		expect(canMarkOutside({ total: -1000 })).toBe(false);
		expect(canMarkOutside({ total: 1000, plan: {} as never })).toBe(false);
	});
});
