// How a fiscal receipt was paid, as the Tax Administration portal reports
// it, and when to ask whether it was paid in installments.

import type { Expense, PaymentMethod, PlanMethod } from './types';

/** An advance receipt's invoice type (pkg/models.VPInvoiceAdvance). */
export const INVOICE_ADVANCE = 4;

/** From this total (10.000 RSD, in para) a receipt paid by card or cheque may have been paid in installments. */
export const PLAN_PROMPT_MIN = 1000000;

const instrumental: Record<PaymentMethod, string> = {
	card: 'karticom',
	cheque: 'čekovima',
	cash: 'gotovinom',
	instant: 'instant plaćanjem',
	transfer: 'prenosom na račun',
	voucher: 'vaučerom',
	other: 'drugim bezgotovinskim plaćanjem'
};

/** "Plaćeno karticom", "Plaćeno karticom i gotovinom", …; "" when it isn't known. */
export function paymentText(methods: PaymentMethod[] | undefined): string {
	const words = (methods ?? []).map((m) => instrumental[m]).filter(Boolean);
	const last = words.pop();
	if (!last) return '';

	return `Plaćeno ${words.length ? `${words.join(', ')} i ${last}` : last}`;
}

/**
 * The plan to suggest for a receipt that may have been paid in installments: one paid by cheque
 * ('cheques') or card ('card'), of at least 10.000 RSD, without a plan yet. Null when there's
 * nothing to ask, or the user dismissed the question.
 */
export function planPrompt(e: Expense, dismissed: boolean): PlanMethod | null {
	if (dismissed || e.plan || e.currency !== 'RSD' || e.total < PLAN_PROMPT_MIN) return null;
	const methods = e.payment_methods ?? [];
	if (methods.includes('cheque')) return 'cheques';
	if (methods.includes('card')) return 'card';

	return null;
}

const promptKey = (id: string) => `sitnis.plan-prompt-dismissed.${id}`;

/** Whether the user dismissed the installments question for this expense, on this device. */
export function promptDismissed(id: string): boolean {
	try {
		return localStorage.getItem(promptKey(id)) === '1';
	} catch {
		return false;
	}
}

/** Remembers on this device that the user dismissed the installments question for this expense. */
export function dismissPrompt(id: string) {
	try {
		localStorage.setItem(promptKey(id), '1');
	} catch {
		// Private mode: it stays dismissed until the page reloads.
	}
}
