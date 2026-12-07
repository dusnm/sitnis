// Profile photos as blob: URLs. Photos need the session token, which an
// <img> can't send, so they are fetched and kept per user and version;
// a new version replaces (and frees) the old one. The version is in the
// URL, so the browser's cache never answers with an older photo.

import { get } from './api';

const cache = new Map<string, { version: string; url: Promise<string | null> }>();

/** A blob: URL for the user's photo at version, or null without one. */
export function photoURL(userID: string, version?: string): Promise<string | null> {
	if (!version) return Promise.resolve(null);

	const hit = cache.get(userID);
	if (hit?.version === version) return hit.url;

	hit?.url.then((u) => u && URL.revokeObjectURL(u));

	const url = get<Blob>(`/users/${userID}/photo`, { blob: true, query: { v: version } })
		.then(({ data }) => URL.createObjectURL(data))
		.catch(() => null);
	cache.set(userID, { version, url });

	return url;
}

/** Forgets every photo (on sign-out). */
export function clearPhotos() {
	for (const { url } of cache.values()) url.then((u) => u && URL.revokeObjectURL(u));
	cache.clear();
}
