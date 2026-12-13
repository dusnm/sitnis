// Keeping the app up to date. SvelteKit notices a new release (it reads
// /_app/version.json when the app comes back to the screen, and hourly)
// and sets updated.current; the layout then loads the next page in full,
// so the new version arrives between pages, and offers "Osveži" for those
// who stay on one. After an update the app says once what's new.

import { version } from '$app/env';
import { parseVersion, updatedSince } from './changelog';

const KEY = 'sitnis.version';

/** This app's release ("1.1.0"), or null for a development build. */
export const appVersion: string | null = parseVersion(version) ? version.replace(/^v/, '') : null;

/** What the update note shows: the release this device just updated to,
 * until the user closes it; and whether "Osveži" was set aside. */
export const update = $state<{ whatsNew: string | null; dismissed: boolean }>({ whatsNew: null, dismissed: false });

/** Records the version this device runs, and notes an update since the
 * last time. Call once at start. */
export function checkUpdated() {
	if (typeof localStorage === 'undefined') return;
	let seen: string | null = null;
	try {
		seen = localStorage.getItem(KEY);
		if (seen !== version) localStorage.setItem(KEY, version);
	} catch {
		return;
	}

	if (updatedSince(seen, version)) update.whatsNew = appVersion;
}

/** Fetches the new version's files in the background, so reloading is
 * quick and works offline right after. */
export function prefetchUpdate() {
	navigator.serviceWorker
		?.getRegistration()
		.then((r) => r?.update())
		.catch(() => {});
}

/** Loads the new version now. */
export function reload() {
	location.reload();
}
