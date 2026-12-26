import { describe, expect, it } from 'vitest';
import { fold, matches, parts, step, typeahead, type PickOption } from './picker.ts';

const o = (label: string, extra: Partial<PickOption> = {}): PickOption => ({ value: label, label, ...extra });

describe('fold', () => {
	it('reads Serbian letters as typed without diacritics', () => {
		expect(fold('Čajevi, Đumbir, Šećer').text).toBe('cajevi, djumbir, secer');
	});

	it('maps each folded letter back to the original', () => {
		const { text, map } = fold('Đak');
		expect(text).toBe('djak');
		expect(map).toEqual([0, 0, 1, 2]);
	});
});

describe('matches', () => {
	const list = [o('Mleko, mlečni i mešoviti proizvodi, jaja'), o('Sveže i prerađeno meso'), o('Slatki konditori'), o('Šećer i med')];

	it('lists everything, unmarked, when nothing is typed', () => {
		expect(matches(list, '  ').map((m) => m.marks)).toEqual([[], [], [], []]);
	});

	it('finds words at the start of a word, not inside one', () => {
		expect(matches(list, 'jaja').map((m) => m.option.label)).toEqual(['Mleko, mlečni i mešoviti proizvodi, jaja']);
		expect(matches(list, 'eko')).toEqual([]);
	});

	it('needs every typed word, in any order', () => {
		expect(matches(list, 'meso pre').map((m) => m.option.label)).toEqual(['Sveže i prerađeno meso']);
	});

	it('ignores diacritics and reads dj as đ', () => {
		expect(matches(list, 'secer').map((m) => m.option.label)).toEqual(['Šećer i med']);
		expect(matches(list, 'preradj').map((m) => m.option.label)).toEqual(['Sveže i prerađeno meso']);
	});

	it('marks the matched letters of the original label', () => {
		const [m] = matches([o('Prerađeno')], 'preradj');
		expect(parts('Prerađeno', m!.marks)).toEqual([
			{ text: 'Prerađ', mark: true },
			{ text: 'eno', mark: false }
		]);
	});
});

describe('step', () => {
	const list = [o('A', { disabled: true }), o('B'), o('C'), o('D', { disabled: true }), o('E')].map((option) => ({ option }));

	it('skips choices that cannot be picked', () => {
		expect(step(list, 2, 1)).toBe(4);
		expect(step(list, 1, -1)).toBe(1);
	});

	it('stops at the ends', () => {
		expect(step(list, 4, 1)).toBe(4);
		expect(step(list, 4, 10)).toBe(4);
		expect(step(list, 4, -10)).toBe(1);
	});

	it('goes to the first and last that can be picked', () => {
		expect(step(list, 2, 'first')).toBe(1);
		expect(step(list, 2, 'last')).toBe(4);
	});

	it('finds nothing in an empty list', () => {
		expect(step([], -1, 1)).toBe(-1);
	});
});

describe('typeahead', () => {
	const list = [o('Banana'), o('Brašno'), o('Čokolada'), o('Bez kategorije')].map((option) => ({ option }));

	it('jumps to the next label that starts with the letter, wrapping round', () => {
		expect(typeahead(list, 0, 'b')).toBe(1);
		expect(typeahead(list, 1, 'b')).toBe(3);
		expect(typeahead(list, 3, 'b')).toBe(0);
	});

	it('matches longer prefixes from where it is', () => {
		expect(typeahead(list, 0, 'bez')).toBe(3);
		expect(typeahead(list, 0, 'cok')).toBe(2);
	});

	it('stays when nothing matches', () => {
		expect(typeahead(list, 2, 'x')).toBe(2);
	});
});
