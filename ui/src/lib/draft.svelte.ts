// One expense prefilled elsewhere (a scanned IPS payment code) for the new
// expense form. In memory only: what a code holds can be personal, so it
// stays out of the URL and history; a reload opens an empty form.

import type { Expense } from '#lib/types.ts';

let draft: Expense | null = null;

export function setDraft(e: Expense) {
	draft = e;
}

/** The draft, once; null when there is none. */
export function takeDraft(): Expense | null {
	const d = draft;
	draft = null;
	return d;
}
