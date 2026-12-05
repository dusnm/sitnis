// The signed-in user, for the UI: whether there is a session, and who the
// user is (from their household, whose member list marks them).

import { goto } from '$app/navigation';
import { clearSession, configure, get, hasSession, post, saveSession } from './api';
import { forgetPush } from './inbox.svelte';
import type { Household, Session } from './types';

export const session = $state({
	signedIn: hasSession(),
	/** The user's display name and ID, once loaded. */
	name: '',
	userID: '',
	household: null as Household | null
});

configure({
	onSignedOut: () => {
		session.signedIn = false;
		session.household = null;
		goto('/login');
	}
});

/** Stores a new session (after sign-in or registration). */
export function signedIn(s: Session) {
	saveSession(s);
	session.signedIn = true;
}

/** Loads the user's household, and with it their name. */
export async function loadHousehold(): Promise<Household> {
	const { data } = await get<Household>('/household');
	setHousehold(data);

	return data;
}

export function setHousehold(h: Household) {
	session.household = h;
	const me = h.members.find((m) => m.you);
	session.name = me?.display_name ?? '';
	session.userID = me?.user_id ?? '';
}

/** Ends the session on the server (best effort) and here. */
export async function signOut() {
	try {
		await post('/auth/logout');
	} catch {
		// Signed out here either way.
	}

	// Signing out ended the session's push subscription on the server;
	// the browser's goes too.
	forgetPush();
	clearSession();
	session.signedIn = false;
	session.household = null;
	await goto('/login');
}
