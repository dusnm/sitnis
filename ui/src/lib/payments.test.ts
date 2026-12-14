import { describe, expect, it } from 'vitest';
import { paymentText, planPrompt } from './payments';
import type { Expense, Plan } from './types';

const receipt = (over: Partial<Expense> = {}): Expense => ({
	id: 'e1',
	owner_id: 'u1',
	issued_at: '2026-11-25T18:30:52Z',
	total: 1000000,
	currency: 'RSD',
	merchant: 'Tehnika',
	items: [],
	invoice_type: 0,
	payment_methods: ['card'],
	...over
});

describe('paymentText', () => {
	it('names one method or several', () => {
		expect(paymentText(['card'])).toBe('Plaćeno karticom');
		expect(paymentText(['card', 'cash'])).toBe('Plaćeno karticom i gotovinom');
		expect(paymentText(['cheque', 'voucher', 'transfer'])).toBe('Plaćeno čekovima, vaučerom i prenosom na račun');
		expect(paymentText(['instant'])).toBe('Plaćeno instant plaćanjem');
		expect(paymentText(['other'])).toBe('Plaćeno drugim bezgotovinskim plaćanjem');
	});

	it('says nothing when it isn’t known', () => {
		expect(paymentText(undefined)).toBe('');
		expect(paymentText([])).toBe('');
	});
});

describe('planPrompt', () => {
	it('asks about a card or cheque receipt of 10.000 RSD or more', () => {
		expect(planPrompt(receipt(), false)).toBe('card');
		expect(planPrompt(receipt({ payment_methods: ['cash', 'cheque'] }), false)).toBe('cheques');
		expect(planPrompt(receipt({ payment_methods: ['card', 'cheque'], total: 5000000 }), false)).toBe('cheques');
	});

	it('doesn’t ask below 10.000 RSD, or for a refund', () => {
		expect(planPrompt(receipt({ total: 999999 }), false)).toBeNull();
		expect(planPrompt(receipt({ total: -1500000 }), false)).toBeNull();
	});

	it('doesn’t ask when paid otherwise, or when it isn’t known', () => {
		expect(planPrompt(receipt({ payment_methods: ['cash'] }), false)).toBeNull();
		expect(planPrompt(receipt({ payment_methods: ['transfer', 'voucher'] }), false)).toBeNull();
		expect(planPrompt(receipt({ payment_methods: undefined }), false)).toBeNull();
	});

	it('doesn’t ask once there is a plan, or once dismissed', () => {
		const plan: Plan = { method: 'card', fee: 0, installments: [], paid_count: 0, remaining: 0, over_cheque_limit: false };
		expect(planPrompt(receipt({ plan }), false)).toBeNull();
		expect(planPrompt(receipt(), true)).toBeNull();
	});

	it('only asks in dinars', () => {
		expect(planPrompt(receipt({ currency: 'EUR' }), false)).toBeNull();
	});
});
