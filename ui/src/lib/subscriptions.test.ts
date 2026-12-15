import { describe, expect, it } from 'vitest';
import {
	chargesThisMonth,
	dayText,
	monthEnd,
	monthlyEquivalent,
	periodLabel,
	siteHost,
	subscriptionLine,
	subscriptionSums
} from './subscriptions';
import type { Subscription } from './types';

const sub = (s: Partial<Subscription>): Subscription => ({
	id: 's1',
	owner_id: 'u1',
	name: 'Netflix',
	amount: 119900,
	currency: 'RSD',
	period: 'monthly',
	next_due_on: '2026-12-20',
	monthly_amount: 119900,
	created_at: '2026-12-01T10:00:00Z',
	...s
});

describe('periodLabel', () => {
	it('names every period, with the right form of "mesec"', () => {
		expect(periodLabel('weekly')).toBe('nedeljno');
		expect(periodLabel('monthly')).toBe('mesečno');
		expect(periodLabel('yearly')).toBe('godišnje');
		expect(periodLabel('months', 3)).toBe('na 3 meseca');
		expect(periodLabel('months', 6)).toBe('na 6 meseci');
		expect(periodLabel('months', 12)).toBe('na 12 meseci');
		expect(periodLabel('months', 21)).toBe('na 21 mesec');
		expect(periodLabel('months', 22)).toBe('na 22 meseca');
	});
});

describe('monthlyEquivalent', () => {
	it('rounds half up like the server', () => {
		expect(monthlyEquivalent(119900, 'monthly')).toBe(119900);
		expect(monthlyEquivalent(1200000, 'yearly')).toBe(100000);
		expect(monthlyEquivalent(100, 'months', 3)).toBe(33);
		expect(monthlyEquivalent(101, 'months', 2)).toBe(51);
		// 1.000 a week: 52 weeks in 12 months.
		expect(monthlyEquivalent(100000, 'weekly')).toBe(433333);
	});
});

describe('dates', () => {
	it('says today and tomorrow in words', () => {
		expect(dayText('2026-12-16', '2026-12-16')).toBe('danas');
		expect(dayText('2027-01-01', '2026-12-31')).toBe('sutra');
		expect(dayText('2027-01-15', '2026-12-16')).toBe('15. 1. 2027.');
	});

	it('finds the month’s end', () => {
		expect(monthEnd('2026-12-16')).toBe('2026-12-31');
		expect(monthEnd('2028-02-03')).toBe('2028-02-29');
	});

	it('writes a list line', () => {
		expect(subscriptionLine(sub({}), '2026-12-16')).toBe('mesečno · sledeća naplata 20. 12. 2026.');
		expect(subscriptionLine(sub({ cancelled_at: '2026-12-10T10:00:00Z' }), '2026-12-16')).toBe('mesečno · otkazana');
	});
});

describe('this month', () => {
	it('counts the charges left this month', () => {
		expect(chargesThisMonth(sub({}), '2026-12-16')).toBe(1);
		expect(chargesThisMonth(sub({ next_due_on: '2027-01-05' }), '2026-12-16')).toBe(0);
		// 17, 24 and 31 December.
		expect(chargesThisMonth(sub({ period: 'weekly', next_due_on: '2026-12-17' }), '2026-12-16')).toBe(3);
		expect(chargesThisMonth(sub({ cancelled_at: '2026-12-10T10:00:00Z' }), '2026-12-16')).toBe(0);
	});

	it('sums by currency, cancelled ones left out', () => {
		const list = [
			sub({}),
			sub({ id: 's2', amount: 1200, currency: 'EUR', period: 'yearly', next_due_on: '2027-03-01', monthly_amount: 100 }),
			sub({ id: 's3', cancelled_at: '2026-12-01T10:00:00Z' }),
			sub({ id: 's4', amount: 50000, period: 'weekly', next_due_on: '2026-12-24', monthly_amount: 216667 })
		];
		expect(subscriptionSums(list, '2026-12-16')).toEqual([
			{ currency: 'RSD', thisMonth: 119900 + 2 * 50000, monthly: 119900 + 216667 },
			{ currency: 'EUR', thisMonth: 0, monthly: 100 }
		]);
	});
});

describe('siteHost', () => {
	it('shows the host without www', () => {
		expect(siteHost('https://www.netflix.com/rs/')).toBe('netflix.com');
		expect(siteHost('nonsense')).toBe('nonsense');
	});
});
