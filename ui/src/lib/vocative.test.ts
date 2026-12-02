import { describe, expect, it } from 'vitest';
import { vocative } from './vocative';

describe('vocative', () => {
	it('uses the dictionary', () => {
		expect(vocative('Dušan')).toBe('Dušane');
		expect(vocative('aleksandar')).toBe('Aleksandre');
		expect(vocative('MAJA')).toBe('Majo');
		expect(vocative('Tijana')).toBe('Tijana');
		expect(vocative('Ljiljana')).toBe('Ljiljana');
	});

	it('falls back to the suffix rules', () => {
		for (const [name, want] of [
			['Stefan', 'Stefane'],
			['Nikola', 'Nikola'],
			['Milica', 'Milice'],
			['Mica', 'Mico'],
			['Petar', 'Petre'],
			['Vuk', 'Vuče'],
			['Miodrag', 'Miodraže'],
			['Miloš', 'Miloše'],
			['Lazar', 'Lazare'],
			['Nikolaj', 'Nikolaju'],
			['Marija', 'Marija'],
			['Sava', 'Savo'],
			['Milka', 'Milka'],
			['Raka', 'Rako'],
			['Jelisaveta', 'Jelisaveta']
		]) {
			expect(vocative(name), name).toBe(want);
		}
	});

	it('keeps the script', () => {
		expect(vocative('Вук')).toBe('Вуче');
		expect(vocative('Душан')).toBe('Душане');
		expect(vocative('Љиљана')).toBe('Љиљана');
		expect(vocative('Миљан')).toBe('Миљане');
	});

	it('handles blanks', () => {
		expect(vocative('  ')).toBe('');
		expect(vocative(' Ana ')).toBe('Ana');
	});
});
