import { describe, expect, it } from 'vitest';
import { categoryColor, categoryFamily } from './colors';

describe('categoryFamily', () => {
	it('gives every built-in category a family', () => {
		for (let code = 1; code <= 38; code++) {
			expect(categoryFamily({ id: `c${code}`, code })).not.toBe('none');
		}
	});

	it('groups by kind', () => {
		expect(categoryFamily({ code: 1, id: 'a' })).toBe('food');
		expect(categoryFamily({ code: 24, id: 'b' })).toBe('drinks');
		expect(categoryFamily({ code: 38, id: 'c' })).toBe('bills');
	});

	it('keeps a household category in one colour', () => {
		const id = '01a232af-58d1-760c-bfab-4398f9e6e9d0';
		expect(categoryFamily({ id })).toBe(categoryFamily({ id }));
		expect(categoryFamily({ id })).not.toBe('none');
	});

	it('has none for no category', () => {
		expect(categoryColor(null)).toBe('var(--cat-none)');
		expect(categoryColor({})).toBe('var(--cat-none)');
	});
});
