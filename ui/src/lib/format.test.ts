import { describe, expect, it } from 'vitest';
import {
	calendarNames,
	count,
	currencyName,
	moneyParts,
	DISPLAY_CURRENCIES,
	date,
	DATE_PLACEHOLDER,
	dateText,
	fromLocalInput,
	money,
	monthKey,
	parseDateText,
	parseMoney,
	parseTimeText,
	quantity,
	toLocalInput
} from './format';

describe('format', () => {
	it('formats amounts in Serbian', () => {
		expect(money(345600)).toMatch(/^3\.456,00\sRSD$/);
		expect(money(-50)).toMatch(/0,50/);
		expect(money(1250, 'EUR')).toMatch(/12,50/);
	});

	it('parses amounts typed either way', () => {
		expect(parseMoney('1.234,56')).toBe(123456);
		expect(parseMoney('1234.5')).toBe(123450);
		expect(parseMoney('450')).toBe(45000);
		expect(parseMoney('12,345')).toBeNull();
		expect(parseMoney('abc')).toBeNull();
	});

	it('uses Belgrade time', () => {
		// 23:30 UTC on 30 November is 1 December in Belgrade.
		expect(monthKey('2026-11-30T23:30:00Z')).toBe('2026-12');
		expect(date('2026-11-30T23:30:00Z')).toMatch(/1\. decembar 2026/);
		expect(toLocalInput('2026-11-30T23:30:00Z')).toBe('2026-12-01T00:30');
	});

	it('formats quantities', () => {
		expect(quantity(1500)).toBe('1,5');
		expect(quantity(1000)).toBe('1');
	});
});

describe('fromLocalInput', () => {
	it('reads Belgrade time in winter and summer', () => {
		expect(fromLocalInput('2026-01-15T10:30')).toBe('2026-01-15T09:30:00.000Z');
		expect(fromLocalInput('2026-07-15T10:30')).toBe('2026-07-15T08:30:00.000Z');
		expect(fromLocalInput('2026-03-01')).toBe('2026-02-28T23:00:00.000Z');
	});

	it('round-trips with toLocalInput', () => {
		for (const iso of ['2026-11-28T18:15:00.000Z', '2026-03-29T03:00:00.000Z', '2026-10-25T03:30:00.000Z']) {
			expect(fromLocalInput(toLocalInput(iso))).toBe(iso);
		}
	});
});

describe('count', () => {
	it('picks the Serbian plural', () => {
		const s = (n: number) => count(n, 'stavka', 'stavke', 'stavki');
		expect([1, 2, 4, 5, 11, 12, 14, 21, 22, 63, 100, 111].map(s)).toEqual([
			'1 stavka',
			'2 stavke',
			'4 stavke',
			'5 stavki',
			'11 stavki',
			'12 stavki',
			'14 stavki',
			'21 stavka',
			'22 stavke',
			'63 stavke',
			'100 stavki',
			'111 stavki'
		]);
	});
});

describe('Serbian date fields', () => {
	it('shows dates as Intl does for sr-Latn-RS', () => {
		expect(dateText('2026-12-02')).toBe('2. 12. 2026.');
		expect(dateText('')).toBe('');
		expect(DATE_PLACEHOLDER).toBe('dd. mm. gggg.');
	});

	it('reads typed dates', () => {
		for (const s of ['2. 12. 2026.', '2.12.2026', '02.12.2026.', ' 2 . 12 . 2026 ', '2/12/2026', '2-12-2026']) {
			expect(parseDateText(s), s).toBe('2026-12-02');
		}
		for (const s of ['31. 2. 2026.', '2026-12-02', '12/2026', '', '32.1.2026']) expect(parseDateText(s), s).toBeNull();
	});

	it('reads 24-hour times', () => {
		expect(parseTimeText('9:05')).toBe('09:05');
		expect(parseTimeText('09.05')).toBe('09:05');
		expect(parseTimeText('2359')).toBe('23:59');
		for (const s of ['24:00', '9:60', 'noon', '']) expect(parseTimeText(s), s).toBeNull();
	});

	it('names months and weekdays from Monday', () => {
		expect(calendarNames.weekdaysLong[0]).toBe('ponedeljak');
		expect(calendarNames.weekdaysLong[6]).toBe('nedelja');
		expect(calendarNames.month(2026, 11)).toMatch(/decembar 2026/);
	});
});

describe('currencyName', () => {
	it('names the display currencies in Serbian', () => {
		expect(DISPLAY_CURRENCIES.map(currencyName)).toEqual(['srpski dinar', 'evro', 'američki dolar', 'švajcarski franak', 'britanska funta']);
	});
});

describe('moneyParts', () => {
	it('splits money() into the number and the currency', () => {
		for (const [minor, cur] of [
			[345600, 'RSD'],
			[28443, 'EUR'],
			[-5000, 'RSD'],
			[120000, 'JPY']
		] as const) {
			const p = moneyParts(minor, cur);
			const joined = p.before ? `${p.currency} ${p.number}` : `${p.number} ${p.currency}`;
			expect(joined.replace(/\s/g, ' ')).toBe(money(minor, cur).replace(/\s/g, ' '));
		}
	});

	it('keeps the number whole', () => {
		expect(moneyParts(345600, 'RSD')).toMatchObject({ number: '3.456,00', currency: 'RSD', before: false });
	});
});
