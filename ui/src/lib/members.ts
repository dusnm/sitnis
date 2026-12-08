import type { Household } from './types.ts';

/** A member's display name by user ID, for whose an expense is. */
export function memberName(h: Household | null, userID: string): string {
	return h?.members.find((m) => m.user_id === userID)?.display_name ?? 'Bivši član';
}

/** Whether the household has other members, whom expenses can be for. */
export function shared(h: Household | null): boolean {
	return (h?.members.length ?? 0) > 1;
}

/**
 * Whom an expense can be for: you first ("Milica (vi)"), then the others by name.
 * A former member who still owns it (ownerID) is kept at the end.
 */
export function memberChoices(h: Household | null, ownerID = ''): { id: string; label: string }[] {
	if (!h) return [];

	const me = h.members.find((m) => m.you);
	const others = h.members
		.filter((m) => !m.you)
		.sort((a, b) => a.display_name.localeCompare(b.display_name, 'sr'))
		.map((m) => ({ id: m.user_id, label: m.display_name }));
	const out = me ? [{ id: me.user_id, label: `${me.display_name} (vi)` }, ...others] : others;

	if (ownerID && !out.some((c) => c.id === ownerID)) out.push({ id: ownerID, label: 'Bivši član' });

	return out;
}

/** "uneo/la X" when someone other than the owner entered the expense. */
export function addedByNote(h: Household | null, e: { owner_id: string; added_by?: string }): string {
	return e.added_by && e.added_by !== e.owner_id ? `uneo/la ${memberName(h, e.added_by)}` : '';
}
