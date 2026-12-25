import { describe, expect, it } from 'vitest';
import { destination, groups, hint, keysOf, leaders, matches, matchesCombo, titled } from './shortcuts.ts';

const key = (k: string, mods: Partial<Record<'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey', boolean>> = {}) => ({
	key: k,
	ctrlKey: false,
	metaKey: false,
	altKey: false,
	shiftKey: false,
	...mods
});

describe('matches', () => {
	it('takes Ctrl elsewhere and ⌘ on a Mac', () => {
		expect(matches(key('d', { ctrlKey: true }), 'bookmark', false)).toBe(true);
		expect(matches(key('d', { metaKey: true }), 'bookmark', false)).toBe(false);
		expect(matches(key('d', { metaKey: true }), 'bookmark', true)).toBe(true);
		expect(matches(key('d', { ctrlKey: true }), 'bookmark', true)).toBe(false);
	});

	it('wants the modifiers exactly', () => {
		expect(matches(key('d'), 'bookmark', false)).toBe(false);
		// M for mark, as in vim, beside J and K.
		expect(matches(key('m'), 'bookmark', false)).toBe(true);
		expect(matches(key('m'), 'bookmark-row', true)).toBe(true);
		expect(matches(key('m', { ctrlKey: true }), 'bookmark-row', false)).toBe(false);
		expect(matches(key('D', { ctrlKey: true, shiftKey: true }), 'bookmark', false)).toBe(false);
		expect(matches(key('d', { ctrlKey: true, altKey: true }), 'bookmark', false)).toBe(false);
		expect(matches(key('r'), 'split', false)).toBe(true);
		expect(matches(key('r', { ctrlKey: true }), 'split', false)).toBe(false);
		expect(matches(key('R', { shiftKey: true }), 'split', false)).toBe(false);
	});

	it('takes ? and / however the layout gives them', () => {
		expect(matches(key('?', { shiftKey: true }), 'shortcuts', false)).toBe(true);
		expect(matches(key('?'), 'shortcuts', false)).toBe(true);
		expect(matches(key('/', { ctrlKey: true }), 'shortcuts', false)).toBe(true);
		expect(matches(key('/'), 'shortcuts', false)).toBe(false);
	});

	it('knows no unknown shortcut', () => {
		expect(matches(key('x'), 'nope', false)).toBe(false);
	});
});

describe('labels', () => {
	it('names the keys for the platform', () => {
		expect(keysOf({ key: 'd', mod: true }, false)).toEqual(['Ctrl', 'D']);
		expect(keysOf({ key: 'd', mod: true }, true)).toEqual(['⌘', 'D']);
		expect(keysOf({ key: 'enter' }, false)).toEqual(['Enter']);
		expect(hint('print', false)).toBe('Ctrl+P');
		expect(hint('print', true)).toBe('⌘P');
		expect(titled('Raspodeli račun', 'split', false)).toBe('Raspodeli račun (R)');
	});
});

describe('groups', () => {
	it('gives no two shortcuts of a page the same keys', () => {
		const pages = [
			['Svuda', 'Idi na', 'Spisak troškova'],
			['Svuda', 'Idi na', 'Trošak']
		];
		for (const titles of pages) {
			const seen = new Set<string>();
			for (const g of groups.filter((g) => titles.includes(g.title))) {
				for (const s of g.shortcuts) {
					for (const c of s.combos) {
						const id = keysOf(c, false).join('+');
						expect(seen.has(id), id).toBe(false);
						seen.add(id);
						expect(matchesCombo(key(c.key, { ctrlKey: !!c.mod, shiftKey: !!c.shift }), c, false, c.after)).toBe(true);
					}
				}
			}
		}
	});
});

describe('menu', () => {
	it('goes to a page with G, then its letter', () => {
		expect([...leaders]).toEqual(['g']);
		expect(destination(key('t'), 'g', false, false)).toBe('/expenses');
		expect(destination(key('o'), 'g', false, false)).toBe('/obligations');
		expect(destination(key('t'), '', false, false)).toBeUndefined();
		expect(destination(key('x'), 'g', false, false)).toBeUndefined();
		expect(hint('go-expenses', false)).toBe('G T');
	});

	it('opens Podešavanja with Ctrl+, too', () => {
		expect(destination(key(',', { ctrlKey: true }), '', false, false)).toBe('/settings');
		expect(destination(key(',', { metaKey: true }), '', false, true)).toBe('/settings');
	});

	it('goes to Administracija only for administrators', () => {
		expect(destination(key('a'), 'g', false, false)).toBeUndefined();
		expect(destination(key('a'), 'g', true, false)).toBe('/admin');
	});
});
