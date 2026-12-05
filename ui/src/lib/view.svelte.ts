// Which of the user's two currencies amounts are shown in on this device:
// the display currency, or the secondary one (the header's switch). The
// choice is the device's (localStorage), the currencies the account's.

import { profile } from './profile.svelte';
import { pickCurrency, rates } from './rates.svelte';

const KEY = 'sitnis.view-secondary';

function stored(): boolean {
	try {
		return localStorage.getItem(KEY) === '1';
	} catch {
		return false;
	}
}

export const view = $state({ secondary: typeof localStorage === 'undefined' ? false : stored() });

/** Flips every amount to the secondary currency (true) or back. */
export function showSecondary(on: boolean) {
	view.secondary = on;
	try {
		if (on) localStorage.setItem(KEY, '1');
		else localStorage.removeItem(KEY);
	} catch {
		// Private mode: the switch still works until the page reloads.
	}
}

/** The currency amounts are shown in right now, for converting in the browser. */
export function viewCurrency(): string {
	return pickCurrency(rates.list, profile.data?.currency, profile.data?.secondary_currency, view.secondary);
}

/**
 * The currency to ask the server's reports for: the secondary one while
 * the switch is on, else none (the server uses the display currency). The
 * server falls back to dinars when it has no rate.
 */
export function reportCurrency(): string | undefined {
	const s = profile.data?.secondary_currency;
	return view.secondary && s ? s : undefined;
}
