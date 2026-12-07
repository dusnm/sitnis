import { describe, expect, it } from 'vitest';
import { activeCount, categoryIDs, filterQuery, filterSearch, noFilters, readFilters, UNCATEGORIZED } from './filters';

const cats = [
	{ id: 'a', group_id: 'food' },
	{ id: 'b', group_id: 'food' },
	{ id: 'c', group_id: 'home' }
];

describe('filters', () => {
	it('round-trips through the URL, without empty ones or the page', () => {
		const f = { ...noFilters(), q: ' mleko ', merchant: 'Maxi', from: '2026-11-01', sort: 'total_desc' };
		const qs = filterSearch(f, 40);
		expect(qs).toBe('?q=mleko&merchant=Maxi&from=2026-11-01&sort=total_desc&offset=40');
		expect(readFilters(new URLSearchParams(qs))).toEqual({ ...f, q: 'mleko' });
		expect(filterSearch(noFilters())).toBe('');
	});

	it('counts the filters, not the order', () => {
		expect(activeCount({ ...noFilters(), sort: 'oldest' })).toBe(0);
		expect(activeCount({ ...noFilters(), owner: 'x', min: '100', sort: 'oldest' })).toBe(2);
	});

	it('turns a category, a group or none into IDs', () => {
		expect(categoryIDs('', cats)).toBeUndefined();
		expect(categoryIDs(UNCATEGORIZED, cats)).toBeUndefined();
		expect(categoryIDs('c', cats)).toEqual(['c']);
		expect(categoryIDs('group:food', cats)).toEqual(['a', 'b']);
		// An empty group matches nothing rather than everything.
		expect(categoryIDs('group:empty', cats)).toEqual(['00000000-0000-0000-0000-000000000000']);
	});

	it("makes the API's query", () => {
		const q = filterQuery({ ...noFilters(), category: UNCATEGORIZED, min: '1.234,50', max: 'abc', owner: 'u1' }, cats);
		expect(q).toMatchObject({ uncategorized: true, category_id: undefined, min_total: 123450, max_total: undefined, owner_id: 'u1' });

		// Dates are Belgrade days: "to" includes its whole day.
		const d = filterQuery({ ...noFilters(), from: '2026-11-01', to: '2026-11-30' }, cats);
		expect(d.from).toBe('2026-10-31T23:00:00.000Z');
		expect(d.to).toBe('2026-11-30T23:00:00.000Z');
	});
});
