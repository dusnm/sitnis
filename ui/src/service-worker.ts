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
// Font files: only the subsets Serbian needs (Latin, Latin Extended,
// Cyrillic) in woff2 are kept offline. The others (Vietnamese, extended
// Cyrillic, old woff fallbacks) are only fetched by a page that uses them.
const unneededFont = (path: string) =>
	/\.woff$/.test(path) || (/\.woff2$/.test(path) && /-(vietnamese|greek|cyrillic-ext)-/.test(path));
const ASSETS = [...immutable, ...assets]
	.map((f) => abs(f.path))
	.filter((p) => !unneededFont(p))
	.concat(PAGE);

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

// Push notifications (the inbox's, e.g. the monthly report): the server
// sends a title, a line and the page to open. It shows them, and tells
// open pages so their unread badge updates.
interface Push {
	title: string;
	body: string;
	url: string;
	tag?: string;
}

sw.addEventListener('push', (event) => {
	let msg: Push = { title: 'Sitniš', body: 'Imate novo obaveštenje.', url: '/inbox' };
	try {
		msg = { ...msg, ...(event.data?.json() as Partial<Push>) };
	} catch {
		// Not JSON: the generic text.
	}

	event.waitUntil(
		(async () => {
			await sw.registration.showNotification(msg.title, {
				body: msg.body,
				tag: msg.tag,
				icon: '/icons/icon-192.png',
				data: { url: msg.url }
			});

			for (const client of await sw.clients.matchAll({ type: 'window' })) {
				client.postMessage({ type: 'notification' });
			}
		})()
	);
});

sw.addEventListener('notificationclick', (event) => {
	event.notification.close();
	const path = String(event.notification.data?.url ?? '/inbox');
	// Only the app's own pages.
	const target = new URL(path.startsWith('/') && !path.startsWith('//') ? path : '/inbox', sw.location.origin);

	event.waitUntil(
		(async () => {
			const windows = await sw.clients.matchAll({ type: 'window', includeUncontrolled: true });
			const open = windows.find((c) => new URL(c.url).origin === target.origin);
			if (open) {
				await open.focus();
				await open.navigate(target.href).catch(() => open.postMessage({ type: 'open', url: target.pathname }));
				return;
			}

			await sw.clients.openWindow(target.href);
		})()
	);
});
