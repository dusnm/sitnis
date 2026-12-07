import { describe, expect, it } from 'vitest';
import { money } from './format';
import { convert, displayCurrency, hasRate, pickCurrency, sumIn, type RateList } from './rates.svelte';

// The same cases as pkg/rates/convert_test.go: both sides must agree.
const list: RateList = {
	list_date: '2026-12-02',
	nbs_no: 230,
	source: 'Narodna banka Srbije',
	rates: [
		{ currency: 'EUR', unit: 1, middle: '117.65', minor_units: 2 },
		{ currency: 'USD', unit: 1, middle: '108.2929', minor_units: 2 },
		{ currency: 'HUF', unit: 100, middle: '31.8671', minor_units: 2 },
		{ currency: 'JPY', unit: 100, middle: '67.3556', minor_units: 0 },
		{ currency: 'KWD', unit: 1, middle: '350.0446', minor_units: 3 }
	]
};

describe('convert', () => {
	it('matches the server exactly', () => {
		const cases: [number, string, string, number][] = [
			[1250, 'EUR', 'RSD', 147063],
			[-1250, 'EUR', 'RSD', -147063],
			[100, 'EUR', 'RSD', 11765],
			[100000, 'HUF', 'RSD', 31867],
			[1000, 'JPY', 'RSD', 67356],
			[1000, 'KWD', 'RSD', 35004],
			[11765, 'RSD', 'EUR', 100],
			[100, 'USD', 'EUR', 92],
			[4200, 'RSD', 'RSD', 4200],
			[0, 'EUR', 'RSD', 0]
		];
		for (const [amount, from, to, want] of cases) expect(convert(list, amount, from, to), `${amount} ${from}→${to}`).toBe(want);
	});

	it('gives null without a rate or a list', () => {
		expect(convert(list, 100, 'GBP', 'RSD')).toBeNull();
		expect(convert(null, 100, 'EUR', 'RSD')).toBeNull();
		expect(convert(null, 100, 'RSD', 'RSD')).toBe(100);
	});

	it('formats each currency with its own decimals', () => {
		expect(money(1000, 'JPY')).toMatch(/1\.000/);
		expect(money(1000, 'JPY')).not.toMatch(/,00/);
		expect(money(1250, 'EUR')).toMatch(/12,50/);
		expect(money(1500, 'KWD')).toMatch(/1,500/);
	});
});

describe('displayCurrency', () => {
	const list: RateList = {
		list_date: '2026-12-03',
		nbs_no: 231,
		source: 'NBS',
		rates: [{ currency: 'EUR', unit: 1, middle: '117.6467', minor_units: 2 }]
	};

	it('is the chosen currency while it has a rate', () => {
		expect(displayCurrency(list, 'EUR')).toBe('EUR');
		expect(displayCurrency(list, 'RSD')).toBe('RSD');
	});

	it('falls back to dinars without one', () => {
		expect(displayCurrency(list, 'CHF')).toBe('RSD');
		expect(displayCurrency(null, 'EUR')).toBe('RSD');
		expect(displayCurrency(list, undefined)).toBe('RSD');
	});

	it('knows dinars always have a rate', () => {
		expect(hasRate(null, 'RSD')).toBe(true);
		expect(hasRate(list, 'USD')).toBe(false);
	});
});

describe('pickCurrency', () => {
	const list: RateList = {
		list_date: '2026-12-03',
		nbs_no: 231,
		source: 'NBS',
		rates: [{ currency: 'EUR', unit: 1, middle: '117.6467', minor_units: 2 }]
	};

	it('shows the display currency with the switch off', () => {
		expect(pickCurrency(list, 'RSD', 'EUR', false)).toBe('RSD');
	});

	it('shows the secondary currency with the switch on', () => {
		expect(pickCurrency(list, 'RSD', 'EUR', true)).toBe('EUR');
		expect(pickCurrency(list, 'EUR', 'RSD', true)).toBe('RSD');
	});

	it('stays on the display currency without a secondary one', () => {
		expect(pickCurrency(list, 'EUR', undefined, true)).toBe('EUR');
	});

	it('stays on the display currency when the secondary has no rate', () => {
		expect(pickCurrency(list, 'EUR', 'CHF', true)).toBe('EUR');
		expect(pickCurrency(null, 'RSD', 'EUR', true)).toBe('RSD');
	});
});

describe('sumIn', () => {
	it('adds up what converts and lists the rest in its own currency', () => {
		expect(sumIn(list, [['RSD', 10000], ['EUR', 100], ['XYZ', 500]], 'RSD')).toEqual({
			main: { amount: 21765, currency: 'RSD', converted: true },
			rest: [money(500, 'XYZ')]
		});
	});

	it('marks nothing as converted when every amount is in the target', () => {
		expect(sumIn(list, [['RSD', 4200]], 'RSD')).toEqual({ main: { amount: 4200, currency: 'RSD', converted: false }, rest: [] });
	});

	it('has no main sum when nothing converts, nor for nothing', () => {
		expect(sumIn(null, [['EUR', 100]], 'RSD')).toEqual({ main: null, rest: [money(100, 'EUR')] });
		expect(sumIn(list, [], 'RSD')).toEqual({ main: null, rest: [] });
	});
});
