import { describe, expect, it } from 'vitest';
import type { Obligation, Obligations, Subscription } from './types';
import { monthEnd, upcoming } from './upcoming';

const inst = (o: Partial<Obligation>): Obligation => ({
	expense_id: 'e1',
	owner_id: 'u1',
	merchant: 'GIGATRON',
	currency: 'RSD',
	method: 'card',
	n: 1,
	count: 6,
	due_on: '2026-12-24',
	uncashed: false,
	amount: 1500000,
	fee: 0,
	last_due_on: '2027-05-24',
	...o
});

const sub = (s: Partial<Subscription>): Subscription => ({
	id: 's1',
	owner_id: 'u1',
	name: 'Netflix',
	amount: 119900,
	currency: 'RSD',
	period: 'monthly',
	next_due_on: '2026-12-28',
	monthly_amount: 119900,
	created_at: '2026-01-01T00:00:00Z',
	...s
});

const of = (installments: Obligation[], subscriptions: Subscription[] = []): Obligations => ({ installments, subscriptions, sums: [] });

describe('monthEnd', () => {
	it('finds the last day, leap years too', () => {
		expect(monthEnd('2026-12-18')).toBe('2026-12-31');
		expect(monthEnd('2028-02-03')).toBe('2028-02-29');
		expect(monthEnd('2026-04-30')).toBe('2026-04-30');
	});
});

describe('upcoming', () => {
	const today = '2026-12-18';

	it('lists installments up to the month end, the fee included', () => {
		const list = upcoming(of([inst({ fee: 5000 }), inst({ n: 2, due_on: '2027-01-24' })]), today);
		expect(list).toHaveLength(1);
		expect(list[0]).toMatchObject({ date: '2026-12-24', title: 'GIGATRON', amount: 1505000, fee: 5000, href: '/expenses/e1' });
		expect(list[0]?.detail).toMatch(/1 od 6$/);
	});

	it('keeps an uncashed cheque from before today', () => {
		const list = upcoming(of([inst({ method: 'cheques', due_on: '2026-12-02', uncashed: true })]), today);
		expect(list).toMatchObject([{ date: '2026-12-02', uncashed: true }]);
	});

	it("counts a subscription's charge once, a weekly one every week", () => {
		const list = upcoming(
			of(
				[],
				[
					sub({}),
					sub({ id: 's2', name: 'Novine', period: 'weekly', amount: 25000, next_due_on: '2026-12-19' }),
					sub({ id: 's3', next_due_on: '2027-01-02' })
				]
			),
			today
		);
		expect(list.map((x) => [x.date, x.title])).toEqual([
			['2026-12-19', 'Novine'],
			['2026-12-26', 'Novine'],
			['2026-12-28', 'Netflix']
		]);
		expect(list[2]).toMatchObject({ detail: 'Pretplata', href: '/obligations/subscriptions/s1' });
	});

	it('leaves out cancelled subscriptions', () => {
		expect(upcoming(of([], [sub({ cancelled_at: '2026-12-01T10:00:00Z' })]), today)).toEqual([]);
	});

	it('sorts by date, then name, keeping each currency', () => {
		const list = upcoming(of([inst({ merchant: 'Zara', due_on: '2026-12-28', currency: 'EUR' })], [sub({})]), today);
		expect(list.map((x) => `${x.title} ${x.currency}`)).toEqual(['Netflix RSD', 'Zara EUR']);
	});
});
