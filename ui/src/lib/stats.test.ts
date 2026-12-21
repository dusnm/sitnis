import { describe, expect, it } from 'vitest';
import { apiQuery, change, choiceSearch, readChoice, segments, timeBars } from './stats';

describe('stats choice', () => {
	it('round-trips through the URL', () => {
		const c = readChoice(new URLSearchParams('p=6m&offset=-2&owner=abc'));
		expect(c).toEqual({ preset: '6m', offset: -2, from: '', to: '', owner: 'abc', basis: 'paid' });
		expect(choiceSearch(c)).toBe('?p=6m&offset=-2&owner=abc');
		expect(choiceSearch(readChoice(new URLSearchParams()))).toBe('');
		expect(choiceSearch(readChoice(new URLSearchParams('basis=bought')))).toBe('?basis=bought');
	});

	it('ignores bad values', () => {
		expect(readChoice(new URLSearchParams('p=forever&offset=5&basis=later'))).toMatchObject({ preset: 'month', offset: 0, basis: 'paid' });
	});

	it('builds the API query', () => {
		expect(apiQuery(readChoice(new URLSearchParams('p=3m&offset=-1')))).toEqual({
			period: 'months',
			n: 3,
			offset: -1,
			from: undefined,
			to: undefined,
			owner_id: undefined,
			basis: undefined
		});
		expect(apiQuery(readChoice(new URLSearchParams('basis=bought')))).toMatchObject({ period: 'calendar_month', basis: 'bought' });
		expect(apiQuery(readChoice(new URLSearchParams('p=custom&from=2026-11-01')))).toBeNull();
		expect(apiQuery(readChoice(new URLSearchParams('p=custom&from=2026-11-01&to=2026-11-15')))).toMatchObject({
			period: 'custom',
			from: '2026-11-01',
			to: '2026-11-15'
		});
	});

	it('computes the change', () => {
		expect(change(112, 100)).toBe(12);
		expect(change(50, 100)).toBe(-50);
		expect(change(10, 0)).toBeNull();
	});
});

describe('segments', () => {
	it('splits positive totals largest first, the chosen ones last', () => {
		const lines = [
			{ id: '', total: 500 },
			{ id: 'a', total: 100 },
			{ id: 'b', total: 400 },
			{ id: 'c', total: -50 },
			{ id: 'd', total: 0 }
		];
		const out = segments(lines, (l) => !l.id);
		expect(out.map((s) => s.line.id)).toEqual(['b', 'a', '']);
		expect(out.map((s) => s.percent)).toEqual([40, 10, 50]);
		expect(out.reduce((s, x) => s + x.share, 0)).toBeCloseTo(1);
	});

	it('is empty with nothing spent', () => {
		expect(segments([{ total: 0 }, { total: -5 }])).toEqual([]);
	});
});

describe('timeBars', () => {
	const text = (v: number) => `${v / 100} RSD`;

	it('labels days by their number, titled in full', () => {
		const bars = timeBars({ bucket: 'day', over_time: [{ start: '2026-12-07', total: 12345 }] }, text);
		expect(bars).toEqual([{ label: '7', title: '7. decembar 2026.', value: 12345, text: '123.45 RSD' }]);
	});

	it('names weeks by their first day and months by name', () => {
		expect(timeBars({ bucket: 'week', over_time: [{ start: '2026-12-07', total: 0 }] }, text)[0]?.title).toBe(
			'Nedelja od 7. decembar 2026.'
		);
		expect(timeBars({ bucket: 'month', over_time: [{ start: '2026-12-01', total: 0 }] }, text)[0]?.label).toBe('dec');
	});
});
