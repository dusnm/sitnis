import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { configure } from './api';
import { money } from './format';
import {
	convert,
	convertOn,
	displayCurrency,
	hasRate,
	listOn,
	pickCurrency,
	rates,
	resetRates,
	sumConverted,
	sumIn,
	sumOn,
	type RateList
} from './rates.svelte';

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

describe('sumConverted', () => {
	const sums = [
		{ currency: 'RSD', total: 50000, portion: 20000, in: [{ currency: 'EUR', total: 425, portion: 170 }] },
		{
			currency: 'USD',
			total: 1000,
			portion: 1000,
			in: [
				{ currency: 'RSD', total: 100000, portion: 100000 },
				{ currency: 'EUR', total: 855, portion: 855 }
			]
		},
		{ currency: 'GBP', total: 999 }
	];

	it("adds up the server's conversions, each row at its own day's rate", () => {
		expect(sumConverted(sums, 'total', 'RSD')).toEqual({
			main: { amount: 150000, currency: 'RSD', converted: true },
			rest: [money(999, 'GBP')]
		});
		expect(sumConverted(sums, 'portion', 'EUR').main).toEqual({ amount: 170 + 855, currency: 'EUR', converted: true });
	});

	it('takes a sum in the target as is, and falls back to the total for portion', () => {
		expect(sumConverted([{ currency: 'RSD', total: 700 }], 'portion', 'RSD')).toEqual({
			main: { amount: 700, currency: 'RSD', converted: false },
			rest: []
		});
	});
});

describe('listOn and sumOn', () => {
	// Today's list (the 16th) has USD at 110; the 2nd's at 100.
	const usd = (date: string, middle: string): RateList => ({
		list_date: date,
		nbs_no: 1,
		source: 'Narodna banka Srbije',
		rates: [{ currency: 'USD', unit: 1, middle, minor_units: 2 }]
	});

	let asked: string[];
	beforeEach(() => {
		vi.useFakeTimers({ toFake: ['Date'] });
		vi.setSystemTime(new Date('2026-12-16T10:00:00Z'));
		resetRates();
		rates.list = usd('2026-12-16', '110');
		asked = [];
		configure({
			storage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
			fetch: (async (url: string) => {
				const days = new URL(url, 'http://x').searchParams.getAll('day');
				asked.push(...days);
				const map: Record<string, string> = {};
				for (const d of days) if (d >= '2026-12-02') map[d] = '2026-12-02';
				return new Response(JSON.stringify({ data: { days: map, lists: [usd('2026-12-02', '100')] } }), {
					status: 200,
					headers: { 'Content-Type': 'application/json' }
				});
			}) as never
		});
	});
	afterEach(() => {
		vi.useRealTimers();
		resetRates();
	});

	const settle = () => new Promise((r) => setTimeout(r, 0));

	it("keeps a past USD expense at its own day's rate after a newer list arrives", async () => {
		// 10 USD spent on the 3rd (in Belgrade: 23:30 UTC on the 2nd is the 3rd).
		expect(listOn('2026-12-02T23:30:00Z')).toBeUndefined();
		expect(listOn('2026-12-03')).toBeUndefined();
		await settle();

		expect(asked).toEqual(['2026-12-03']);
		const list = listOn('2026-12-03T12:00:00Z');
		expect(list?.list_date).toBe('2026-12-02');
		expect(convert(list ?? null, 1000, 'USD', 'RSD')).toBe(100000);

		// Today and days to come: today's list.
		expect(listOn('2026-12-16T09:00:00Z')).toBe(rates.list);
		expect(listOn('2027-01-15')).toBe(rates.list);
		expect(convert(listOn('2027-01-15') ?? null, 1000, 'USD', 'RSD')).toBe(110000);
	});

	it('sums each amount at its own day, and says when a list is loading', async () => {
		const amounts: [string, number, string][] = [
			['USD', 1000, '2026-12-03T12:00:00Z'],
			['USD', 1000, '2026-12-16T12:00:00Z'],
			['RSD', 500, '2026-11-01T12:00:00Z'],
			['USD', 300, '2026-11-01T12:00:00Z'] // before every list: none
		];
		expect(sumOn(amounts, 'RSD').loading).toBe(true);
		await settle();

		expect(sumOn(amounts, 'RSD')).toEqual({
			main: { amount: 100000 + 110000 + 500, currency: 'RSD', converted: true },
			rest: [money(300, 'USD')],
			loading: false
		});
	});

	it("shows dinar values in another currency at today's rate, rounding once", async () => {
		rates.list = {
			...usd('2026-12-16', '110'),
			rates: [...usd('2026-12-16', '110').rates, { currency: 'EUR', unit: 1, middle: '120', minor_units: 2 }]
		};
		const amounts: [string, number, string][] = [
			['USD', 1000, '2026-12-03T12:00:00Z'], // 1.000 dinars, at the 2nd's 100
			['USD', 1000, '2026-12-16T12:00:00Z'], // 1.100 dinars, at today's 110
			['RSD', 500, '2026-11-01T12:00:00Z'], // 5 dinars
			['EUR', 250, '2026-12-03T12:00:00Z'], // already in euros
			['USD', 300, '2026-11-01T12:00:00Z'] // before every list: none
		];
		sumOn(amounts, 'EUR');
		await settle();

		// 2.105 dinars at 120 = 17,5416… → 17,54, plus 2,50.
		expect(sumOn(amounts, 'EUR')).toEqual({
			main: { amount: 1754 + 250, currency: 'EUR', converted: true },
			rest: [money(300, 'USD')],
			loading: false
		});
	});
});

// The same cases as TestConvertOn in pkg/rates/convert_test.go.
describe('convertOn', () => {
	const l = (usd: string, eur: string): RateList => ({
		list_date: '2026-12-02',
		nbs_no: 1,
		source: 'Narodna banka Srbije',
		rates: [
			{ currency: 'USD', unit: 1, middle: usd, minor_units: 2 },
			{ currency: 'EUR', unit: 1, middle: eur, minor_units: 2 }
		]
	});
	const day = l('100', '116');
	const today = l('110', '120');

	it("fixes the dinar value at the day's list, and shows it at today's", () => {
		const cases: [number, string, string, RateList | null, number][] = [
			[1000, 'USD', 'RSD', day, 100000],
			[1000, 'USD', 'EUR', day, 833],
			[120000, 'RSD', 'EUR', null, 1000],
			[1000, 'EUR', 'EUR', null, 1000],
			[1000, 'EUR', 'RSD', day, 116000],
			[-1000, 'USD', 'EUR', day, -833]
		];
		for (const [amount, from, to, d, want] of cases)
			expect(convertOn(d, today, amount, from, to), `${amount} ${from}→${to}`).toBe(want);
		expect(convertOn(null, today, 1000, 'USD', 'RSD')).toBeNull();
		expect(convertOn(day, null, 1000, 'USD', 'EUR')).toBeNull();
	});
});
