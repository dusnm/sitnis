import type { Household } from './types.ts';

/** A member's display name by user ID, for "who added it". */
export function memberName(h: Household | null, userID: string): string {
	return h?.members.find((m) => m.user_id === userID)?.display_name ?? 'Bivši član';
}
