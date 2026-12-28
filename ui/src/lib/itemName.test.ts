import { describe, expect, it } from 'vitest';
import { quantityText, splitName } from './itemName';

describe('item names', () => {
	it('splits off the till code', () => {
		expect(splitName('Kefir 2,8%, 1kg/KOM/0209361')).toEqual({ name: 'Kefir 2,8%, 1kg', code: '/KOM/0209361', unit: 'kom' });
		expect(splitName('Domaći kupus, rinfuz/0082955')).toEqual({ name: 'Domaći kupus, rinfuz', code: '/0082955', unit: '' });
		expect(splitName('Tikvica bela/KG/0082353')).toEqual({ name: 'Tikvica bela', code: '/KG/0082353', unit: 'kg' });
		expect(splitName('Bela kesa treger.Maxi 2025/KOM')).toEqual({ name: 'Bela kesa treger.Maxi 2025', code: '/KOM', unit: 'kom' });
		expect(splitName('MMM GN PAISAJES PJ      37941249703 / komad')).toEqual({
			name: 'MMM GN PAISAJES PJ',
			code: '      37941249703 / komad',
			unit: 'kom'
		});
	});

	it('keeps names without one', () => {
		for (const n of ['MLEKO 2,8% 1L', 'Pretplata 11/2026', 'SOK 100% NARANDŽA', 'Ljuta papričica, 100', '/KOM/0209361', 'Hleb 1/2', 'Sok jabuka/Milk']) {
			const s = splitName(n);
			expect(s.name + s.code).toBe(n);
		}
		expect(splitName('Pretplata 11/2026').code).toBe('');
		expect(splitName('/KOM/0209361').code).toBe('');
	});

	it('words the quantity', () => {
		expect(quantityText(1000, 13249, 'RSD', 'kom')).toBe('1 kom × 132,49');
		expect(quantityText(1000, 13249, 'RSD', '')).toBe('1 × 132,49');
		expect(quantityText(2418, 9670, 'RSD', 'kg')).toBe('2,418 kg × 39,99');
		expect(quantityText(3000, 29997, 'RSD', '')).toBe('3 × 99,99');
	});
});
