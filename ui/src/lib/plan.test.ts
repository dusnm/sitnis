import { describe, expect, it } from 'vitest';
import {
	belgradeToday,
	byMonth,
	installmentCount,
	installmentLabel,
	monthly,
	overChequeLimit,
	planBadge,
	planSummary,
	schedule,
	sumsByKind,
	tabOf,
	validAmounts
} from './plan';
import type { Obligation, Plan } from './types';

describe('monthly', () => {
	it('keeps the day, or the month’s last', () => {
		expect(monthly('2027-01-31', 4)).toEqual(['2027-01-31', '2027-02-28', '2027-03-31', '2027-04-30']);
		expect(monthly('2027-11-29', 4)).toEqual(['2027-11-29', '2027-12-29', '2028-01-29', '2028-02-29']);
	});

	it('gives nothing for a bad date or no count', () => {
		expect(monthly('15. 1. 2027.', 3)).toEqual([]);
		expect(monthly('2027-01-15', 0)).toEqual([]);
	});
});

describe('schedule', () => {
	it('matches the server', () => {
		// 60.000 RSD in 12 with a 600 RSD fee: 5.050 a month.
		const s = schedule(6000000, 60000, Array(12).fill(1));
		expect(s.amounts.every((a) => a === 500000)).toBe(true);
		expect(s.fees.every((f) => f === 5000)).toBe(true);

		expect(schedule(10000, 100, [1, 1, 1])).toEqual({ amounts: [3334, 3333, 3333], fees: [34, 33, 33] });
		// Typed amounts are kept.
		expect(schedule(1000000, 0, [500000, 300000, 200000]).amounts).toEqual([500000, 300000, 200000]);
	});
});

describe('validAmounts', () => {
	it('needs positive amounts adding up to the total', () => {
		expect(validAmounts(1000, [500, 500])).toBe(true);
		expect(validAmounts(1000, [500, 400])).toBe(false);
		expect(validAmounts(1000, [1000, 0])).toBe(false);
		expect(validAmounts(1000, [])).toBe(false);
		expect(validAmounts(37, Array(37).fill(1))).toBe(false);
	});
});

describe('overChequeLimit', () => {
	it('warns only about cheques in dinars above 5.000', () => {
		expect(overChequeLimit('cheques', 'RSD', [500000, 400000], [1, 0])).toBe(true);
		expect(overChequeLimit('cheques', 'RSD', [500000, 500000], [0, 0])).toBe(false);
		expect(overChequeLimit('card', 'RSD', [900000], [0])).toBe(false);
		expect(overChequeLimit('cheques', 'EUR', [900000], [0])).toBe(false);
	});
});

describe('belgradeToday', () => {
	it('is the date in Belgrade', () => {
		// 23:30 UTC on 14 December is already the 15th in Belgrade.
		expect(belgradeToday(new Date('2026-12-14T23:30:00Z'))).toBe('2026-12-15');
		expect(belgradeToday(new Date('2026-07-01T12:00:00Z'))).toBe('2026-07-01');
	});
});

const plan = (p: Partial<Plan>): Plan => ({
	method: 'card',
	fee: 0,
	installments: [],
	paid_count: 0,
	remaining: 0,
	over_cheque_limit: false,
	...p
});

describe('summaries', () => {
	const twelve = Array.from({ length: 12 }, (_, i) => ({
		n: i + 1,
		due_on: '2027-01-15',
		value: 1,
		amount: 500000,
		fee: 5000,
		uncashed: false,
		paid: i < 3
	}));

	it('say what is paid and what is left', () => {
		const p = plan({ installments: twelve, paid_count: 3, remaining: 9 * 505000 });
		expect(planSummary(p, 'RSD').replace(/\s/g, ' ')).toBe('Kartica na rate · 3 od 12 plaćeno · još 45.450,00 RSD');
		expect(planSummary({ ...p, paid_count: 12, remaining: 0 }, 'RSD')).toBe('Kartica na rate · 12 od 12 plaćeno · sve plaćeno');
		expect(planBadge(p)).toBe('na rate 3/12');
		expect(planBadge({ ...p, method: 'cheques' })).toBe('čekovi 3/12');
	});

	it('name installments', () => {
		expect(installmentLabel('card', 3, 12)).toBe('rata 3 od 12');
		expect(installmentLabel('cheques', 2, 6)).toBe('ček 2 od 6');
		expect(installmentCount('card', 12)).toBe('12 rata');
		expect(installmentCount('card', 3)).toBe('3 rate');
		expect(installmentCount('cheques', 3)).toBe('3 čeka');
		expect(installmentCount('cheques', 1)).toBe('1 ček');
	});
});

describe('byMonth', () => {
	const o = (due_on: string, amount: number, currency = 'RSD'): Obligation => ({
		expense_id: 'e',
		owner_id: 'u',
		merchant: 'Gigatron',
		currency,
		method: 'card',
		n: 1,
		count: 2,
		due_on,
		uncashed: false,
		amount,
		fee: 50,
		last_due_on: '2027-02-15'
	});

	it('groups by month with totals per currency', () => {
		const groups = byMonth([o('2027-01-15', 1000), o('2027-01-20', 500, 'EUR'), o('2027-02-15', 1000)]);
		expect(groups.map((g) => g.month)).toEqual(['2027-01', '2027-02']);
		expect(groups[0].totals.get('RSD')).toBe(1050);
		expect(groups[0].totals.get('EUR')).toBe(550);
		expect(groups[1].items).toHaveLength(1);
	});
});

describe('sumsByKind', () => {
	const o = (x: Partial<Obligation>): Obligation => ({
		expense_id: 'e1',
		owner_id: 'u1',
		merchant: 'Tehnomanija',
		currency: 'RSD',
		method: 'card',
		n: 1,
		count: 3,
		due_on: '2026-12-20',
		uncashed: false,
		amount: 10000,
		fee: 100,
		last_due_on: '2027-02-20',
		...x
	});

	it('sums this month, an old uncashed cheque included, and all that is left', () => {
		const list = [
			o({}),
			o({ n: 2, due_on: '2027-01-20' }),
			o({ method: 'cheques', due_on: '2026-11-30', uncashed: true, fee: 0 }),
			o({ currency: 'EUR', amount: 500, fee: 0, due_on: '2027-01-02' })
		];
		expect(sumsByKind(list, '2026-12-16')).toEqual([
			{ currency: 'RSD', thisMonth: 10100 + 10000, remaining: 30200 },
			{ currency: 'EUR', thisMonth: 0, remaining: 500 }
		]);
	});

	it('puts deferred and other plans under Drugo', () => {
		expect(tabOf('card')).toBe('kartica');
		expect(tabOf('cheques')).toBe('cekovi');
		expect(tabOf('deferred')).toBe('drugo');
		expect(tabOf('other')).toBe('drugo');
	});
});
