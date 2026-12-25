import { describe, expect, it } from 'vitest';
import { activeCount, categoryQuery, filterQuery, filterSearch, noFilters, readFilters, UNCATEGORIZED } from './filters';

describe('filters', () => {
	it('round-trips through the URL, without empty ones or the page', () => {
		const f = { ...noFilters(), q: ' mleko ', merchant: 'Maxi', from: '2026-11-01', sort: 'total_desc' };
		const qs = filterSearch(f, 40);
		expect(qs).toBe('?q=mleko&merchant=Maxi&from=2026-11-01&sort=total_desc&offset=40');
		expect(readFilters(new URLSearchParams(qs))).toEqual({ ...f, q: 'mleko' });
		expect(filterSearch(noFilters())).toBe('');
	});

	it('keeps the bookmarked filter in the URL and sends it as true', () => {
		const f = { ...noFilters(), bookmarked: '1', from: '2026-01-01' };
		const qs = filterSearch(f);
		expect(qs).toBe('?from=2026-01-01&bookmarked=1');
		expect(readFilters(new URLSearchParams(qs))).toEqual(f);
		expect(activeCount(f)).toBe(2);
		expect(filterQuery(f).bookmarked).toBe(true);
		expect(filterQuery(noFilters()).bookmarked).toBeUndefined();
	});

	it('counts the filters, not the order', () => {
		expect(activeCount({ ...noFilters(), sort: 'oldest' })).toBe(0);
		expect(activeCount({ ...noFilters(), owner: 'x', min: '100', sort: 'oldest' })).toBe(2);
	});

	it('turns a category, a group or none into parameters', () => {
		const none = { category_id: undefined, category_group_id: undefined, uncategorized: undefined };
		expect(categoryQuery('')).toEqual(none);
		expect(categoryQuery(UNCATEGORIZED)).toEqual({ ...none, uncategorized: true });
		expect(categoryQuery('c')).toEqual({ ...none, category_id: ['c'] });
		// A group is sent as one, so its receipts without items match too.
		expect(categoryQuery('group:food')).toEqual({ ...none, category_group_id: ['food'] });
	});

	it("makes the API's query", () => {
		const q = filterQuery({ ...noFilters(), category: UNCATEGORIZED, min: '1.234,50', max: 'abc', owner: 'u1' });
		expect(q).toMatchObject({ uncategorized: true, category_id: undefined, min_total: 123450, max_total: undefined, owner_id: 'u1' });

		// Dates are Belgrade days: "to" includes its whole day.
		const d = filterQuery({ ...noFilters(), from: '2026-11-01', to: '2026-11-30' });
		expect(d.from).toBe('2026-10-31T23:00:00.000Z');
		expect(d.to).toBe('2026-11-30T23:00:00.000Z');
	});
});
