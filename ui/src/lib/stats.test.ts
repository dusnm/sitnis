import { describe, expect, it } from 'vitest';
import { apiQuery, change, choiceSearch, readChoice } from './stats';

describe('stats choice', () => {
	it('round-trips through the URL', () => {
		const c = readChoice(new URLSearchParams('p=6m&offset=-2&owner=abc'));
		expect(c).toEqual({ preset: '6m', offset: -2, from: '', to: '', owner: 'abc' });
		expect(choiceSearch(c)).toBe('?p=6m&offset=-2&owner=abc');
		expect(choiceSearch(readChoice(new URLSearchParams()))).toBe('');
	});

	it('ignores bad values', () => {
		expect(readChoice(new URLSearchParams('p=forever&offset=5'))).toMatchObject({ preset: 'month', offset: 0 });
	});

	it('builds the API query', () => {
		expect(apiQuery(readChoice(new URLSearchParams('p=3m&offset=-1')))).toEqual({
			period: 'months', n: 3, offset: -1, from: undefined, to: undefined, owner_id: undefined
		});
		expect(apiQuery(readChoice(new URLSearchParams('p=custom&from=2026-11-01')))).toBeNull();
		expect(apiQuery(readChoice(new URLSearchParams('p=custom&from=2026-11-01&to=2026-11-15')))).toMatchObject({
			period: 'custom', from: '2026-11-01', to: '2026-11-15'
		});
	});

	it('computes the change', () => {
		expect(change(112, 100)).toBe(12);
		expect(change(50, 100)).toBe(-50);
		expect(change(10, 0)).toBeNull();
	});
});
