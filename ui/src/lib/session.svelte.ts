// The signed-in user, for the UI: whether there is a session, and who the
// user is (from their household, whose member list marks them).

import { goto } from '$app/navigation';
import { clearSession, configure, get, hasSession, post, refreshSession, saveSession } from './api';
import { gateAllows } from './email';
import { forgetPush } from './inbox.svelte';
import type { Household, Me, Session } from './types';

export const session = $state({
	signedIn: hasSession(),
	/** The user's display name and ID, once loaded. */
	name: '',
	userID: '',
	household: null as Household | null,
	/** Whether the address is confirmed, and must be (GET /me); null until loaded. */
	me: null as Me | null
});

configure({
	onSignedOut: () => {
		session.signedIn = false;
		session.household = null;
		session.me = null;
		goto('/login');
	},
	// The server blocks the account until its address is confirmed: show
	// the screen for that (settings and the mailed links stay open).
	onUnverified: () => {
		if (session.me) session.me.email_verified = false;
		else loadMe().catch(() => {});
		if (!gateAllows(location.pathname)) goto('/verify-email', { replace: true });
	}
});

/** Loads whether the user's address is confirmed and must be. */
export async function loadMe(): Promise<Me> {
	const { data } = await get<Me>('/me');
	session.me = data;

	return data;
}

/**
 * After the address is confirmed while signed in: a new token (an
 * unconfirmed account's lacks sync access) and the new state.
 */
export async function afterVerified() {
	if (!session.signedIn) return;
	await refreshSession();
	if (!session.signedIn) return;
	await loadMe().catch(() => {
		if (session.me) session.me.email_verified = true;
	});
}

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
	session.me = null;
	await goto('/login');
}
