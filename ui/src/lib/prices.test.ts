import { describe, expect, it } from 'vitest';
import { changeText, priceChange, summarize, type Purchase } from './prices';

const buy = (day: number, unit: number, currency = 'RSD', previous?: number): Purchase => ({
	item_id: `i${day}`,
	expense_id: `e${day}`,
	owner_id: 'u',
	issued_at: `2026-11-${String(day).padStart(2, '0')}T10:00:00Z`,
	currency,
	merchant: { name: `Shop ${day}` },
	quantity_milli: 1000,
	total: unit,
	unit_price: unit,
	previous_unit_price: previous
});

describe('price history', () => {
	it('works out changes', () => {
		expect(priceChange(41999, 39999)).toBe(5);
		expect(priceChange(37999, 39999)).toBe(-5);
		expect(priceChange(10050, 10000)).toBe(0.5);
		expect(priceChange(100)).toBeNull();
		expect(priceChange(100, 0)).toBeNull();
	});

	it('words changes', () => {
		expect(changeText(5.3)).toBe('+5,3%');
		expect(changeText(-2)).toBe('−2%');
		expect(changeText(0)).toBe('bez promene');
	});

	it('sums up one currency', () => {
		// Newest first, as the API lists them.
		const list = [buy(12, 450, 'EUR'), buy(9, 41999, 'RSD', 39999), buy(5, 37999, 'RSD', 39999), buy(1, 39999)];
		const s = summarize(list, 'RSD');
		expect(s?.count).toBe(3);
		expect(s?.latest.item_id).toBe('i9');
		expect(s?.lowest.item_id).toBe('i5');
		expect(s?.highest.item_id).toBe('i9');
		expect(s?.overall).toBe(5);
		expect(summarize([buy(1, 100)], 'RSD')?.overall).toBeNull();
		expect(summarize(list, 'USD')).toBeNull();
	});

	it('keeps the later of equal prices', () => {
		const s = summarize([buy(9, 100), buy(5, 100)], 'RSD');
		expect(s?.lowest.item_id).toBe('i9');
		expect(s?.highest.item_id).toBe('i9');
	});
});
