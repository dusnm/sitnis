import { describe, expect, it } from 'vitest';
import { allot, amountText, apportion, meterLevel, periodText, rebalance, WHOLE } from './budget';

const sum = (a: number[]) => a.reduce((x, y) => x + y, 0);

describe('apportion', () => {
	it('adds up exactly, largest remainder first', () => {
		expect(apportion(10000, [1, 1, 1])).toEqual([3334, 3333, 3333]);
		expect(apportion(7, [1, 2])).toEqual([2, 5]);
	});

	it('splits evenly without weights', () => {
		expect(apportion(10, [0, 0, 0])).toEqual([4, 3, 3]);
	});
});

describe('rebalance', () => {
	it('gives the rest to the others in proportion', () => {
		const out = rebalance([5000, 3000, 2000], 0, 6000);
		expect(out).toEqual([6000, 2400, 1600]);
		expect(sum(out)).toBe(WHOLE);
	});

	it('never goes below zero or above the whole', () => {
		expect(rebalance([5000, 5000], 1, 12000)).toEqual([0, WHOLE]);
		expect(rebalance([5000, 5000], 1, -5)).toEqual([WHOLE, 0]);
	});

	it('shares the rest equally when the others had none', () => {
		const out = rebalance([WHOLE, 0, 0], 0, 4000);
		expect(out).toEqual([4000, 3000, 3000]);
	});

	it('keeps any split adding up', () => {
		let s = [2500, 2500, 2500, 2500];
		for (const [i, v] of [
			[0, 7333],
			[3, 1],
			[1, 9999],
			[2, 0]
		])
			s = rebalance(s, i, v);
		expect(sum(s)).toBe(WHOLE);
		expect(s.every((x) => x >= 0)).toBe(true);
	});
});

describe('allot', () => {
	it('splits an amount by shares, adding up', () => {
		expect(allot(100001, [5000, 5000])).toEqual([50001, 50000]);
		expect(allot(100, [0, 0])).toEqual([0, 0]);
	});
});

describe('text', () => {
	it('writes amounts as typed and periods short', () => {
		expect(amountText(8000000)).toBe('80000');
		expect(amountText(8000050)).toBe('80000,50');
		expect(amountText(0)).toBe('');
		expect(periodText('2026-12-15', '2027-01-14')).toMatch(/^15\. dec\.? – 14\. jan\.?$/);
	});
});

describe('meterLevel', () => {
	it('goes green, yellow, red, then overdrawn at the cap', () => {
		expect(meterLevel(0, 100)).toBe('ok');
		expect(meterLevel(74, 100)).toBe('ok');
		expect(meterLevel(75, 100)).toBe('warn');
		expect(meterLevel(90, 100)).toBe('high');
		expect(meterLevel(99, 100)).toBe('high');
		expect(meterLevel(100, 100)).toBe('over');
		expect(meterLevel(150, 100)).toBe('over');
	});
});

describe('locked shares', () => {
	const shares = [5000, 2000, 2000, 1000];
	const locked = [false, true, false, false];

	it('keeps a locked share put and moves only the free ones', () => {
		const out = rebalance(shares, 0, 6000, locked);
		expect(out[1]).toBe(2000);
		expect(out[0]).toBe(6000);
		expect(out.reduce((a, b) => a + b, 0)).toBe(WHOLE);
		expect(out[2]).toBeGreaterThan(out[3]);
	});

	it("can't take what the locked groups hold", () => {
		expect(rebalance(shares, 0, 9500, locked)).toEqual([8000, 2000, 0, 0]);
	});

	it('moves nothing when no other group can give way', () => {
		const all = [false, true, true, true];
		expect(rebalance(shares, 0, 7000, all)).toEqual(shares);
	});
});
