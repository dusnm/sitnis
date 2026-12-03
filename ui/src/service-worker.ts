/// <reference no-default-lib="true"/>
/// <reference lib="esnext" />
/// <reference lib="webworker" />

// Makes the installed app start instantly and open offline: it keeps the
// app's own files (the hashed build, icons, the manifest) and its page.
// It never touches the API, so no expenses or other user data are stored
// on the device, and signing out leaves nothing behind.

import { version } from '$app/env';
import { assets, immutable } from '$app/manifest';

const sw = self as unknown as ServiceWorkerGlobalScope;

const CACHE = `sitnis-${version}`;
// The page every route is (the app is a single-page app): cached from the
// server, so it keeps the server's headers, among them its CSP.
const PAGE = '/';
// The app's paths are relative to its base path, which is the root.
const abs = (path: string) => '/' + path.replace(/^\/+/, '');
const ASSETS = [...immutable, ...assets].map((f) => abs(f.path)).concat(PAGE);

// The server's own paths; the app's routes are everything else.
const SERVER = ['/api/', '/swagger/', '/.well-known/'];

sw.addEventListener('install', (event) => {
	event.waitUntil(
		(async () => {
			const cache = await caches.open(CACHE);
			await cache.addAll(ASSETS);
			// A new version takes over at once: pages are loaded from the
			// network first, so tabs pick it up on their next navigation.
			await sw.skipWaiting();
		})()
	);
});

sw.addEventListener('activate', (event) => {
	event.waitUntil(
		(async () => {
			for (const key of await caches.keys()) {
				if (key !== CACHE) await caches.delete(key);
			}

			await sw.clients.claim();
		})()
	);
});

sw.addEventListener('fetch', (event) => {
	const req = event.request;
	if (req.method !== 'GET') return;

	const url = new URL(req.url);
	if (url.origin !== sw.location.origin || SERVER.some((p) => url.pathname.startsWith(p))) return;

	if (req.mode === 'navigate') {
		event.respondWith(page(req));
		return;
	}

	// The app's files: from the cache when there, else from the network.
	if (ASSETS.includes(url.pathname)) {
		event.respondWith(caches.match(url.pathname).then((hit) => hit ?? fetch(req)));
	}
});

// A page load: the network first, so a new version shows at once; offline,
// the cached page, whose router then shows the route.
async function page(req: Request): Promise<Response> {
	try {
		const res = await fetch(req);
		if (res.ok) {
			const cache = await caches.open(CACHE);
			await cache.put(PAGE, res.clone());
		}

		return res;
	} catch (err) {
		const cached = await caches.match(PAGE);
		if (cached) return cached;
		throw err;
	}
}
