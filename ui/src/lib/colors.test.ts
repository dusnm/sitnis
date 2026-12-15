import { describe, expect, it } from 'vitest';
import { categoryColor, categoryFamily, groupColor, groupFamily } from './colors';

describe('groupFamily', () => {
	it('gives every default group its own family', () => {
		const seen = new Set<string>();
		for (let code = 1; code <= 13; code++) seen.add(groupFamily({ id: `g${code}`, code }));
		expect(seen.size).toBe(13);
		expect(seen.has('none')).toBe(false);
		expect(groupFamily({ id: 'x', code: 13 })).toBe('other');
	});

	it('keeps a household group in one colour', () => {
		const id = '01a232af-58d1-760c-bfab-4398f9e6e9d0';
		expect(groupFamily({ id })).toBe(groupFamily({ id }));
		expect(['none', 'other']).not.toContain(groupFamily({ id }));
	});

	it('has none for no group', () => {
		expect(groupColor(null)).toBe('var(--cat-none)');
	});
});

describe('categoryColor', () => {
	it('takes the group colour when it is known', () => {
		expect(categoryColor({ id: 'a', code: 1 }, { id: 'g', code: 11 })).toBe('var(--cat-cafe)');
	});

	it('falls back to the default group of a built-in category', () => {
		for (let code = 1; code <= 39; code++) expect(categoryFamily({ id: `c${code}`, code })).not.toBe('none');
		expect(categoryFamily({ code: 1, id: 'a' })).toBe('food');
		expect(categoryFamily({ code: 24, id: 'b' })).toBe('drinks');
		expect(categoryFamily({ code: 22, id: 'b' })).toBe('kids');
		expect(categoryFamily({ code: 38, id: 'c' })).toBe('bills');
		expect(categoryFamily({ code: 39, id: 'd' })).toBe('school');
		expect(categoryFamily({ id: 'own' })).toBe('other');
	});

	it('has none for no category', () => {
		expect(categoryColor(null)).toBe('var(--cat-none)');
		expect(categoryColor({})).toBe('var(--cat-none)');
	});
});
