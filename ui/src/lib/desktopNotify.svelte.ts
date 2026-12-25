// System notifications in the desktop app (desktop/). Its web views have
// no push service, so while the app is open this page watches the inbox
// and asks the app to show what's new, saying what a push would say
// (pkg/services/notifications). The app skips them while its window is in
// front, where the badge shows them, and opens the page on a click.

import { appFeatures, isDesktop, showNotification, type DesktopNotice } from './desktop';
import { count, date, money } from './format';
import { inbox, listNotifications, refreshUnread, reportMonth } from './inbox.svelte';
import type { Notification } from './types';

/** How often the inbox is checked while the app is open. */
const EVERY_MS = 60_000;

/** At most this many notifications at once; more become one summary. */
const AT_ONCE = 3;

const OFF_KEY = 'sitnis.desktop.notifications';
const SEEN_KEY = 'sitnis.desktop.notified';

export const desktopNotifications = $state({
	/** The app can show them (a newer app; set by startDesktopNotifications). */
	supported: false,
	/** The app has a tray menu showing the unread count and the switch. */
	tray: false,
	/** This computer's choice: on unless turned off in Settings. */
	enabled: storage()?.getItem(OFF_KEY) !== 'off'
});

function storage(): Storage | null {
	try {
		return typeof localStorage === 'undefined' ? null : localStorage;
	} catch {
		return null;
	}
}

/** Turns them on or off on this computer. */
export function setDesktopNotifications(on: boolean): void {
	desktopNotifications.enabled = on;
	if (on) storage()?.removeItem(OFF_KEY);
	else storage()?.setItem(OFF_KEY, 'off');
}

const who = (n: Notification) => n.actor?.display_name ?? 'Član domaćinstva';

/** What the notification for n says, as the server's push would. */
export function noticeFor(n: Notification): DesktopNotice {
	const e = n.expense;
	const expense = e ? `/expenses/${e.id}` : '/inbox';

	switch (n.kind) {
		case 'monthly_report':
			return {
				title: 'Mesečni izveštaj je spreman',
				body: n.report ? `Troškovi za ${reportMonth(n.report).replace(/\.$/, '')} su u Obaveštenjima.` : undefined,
				url: '/inbox'
			};
		case 'expense_assigned':
			return {
				title: `${who(n)} je dodao/la trošak za vas`,
				body: e ? [e.merchant, money(e.total, e.currency)].filter(Boolean).join(', ') : undefined,
				url: expense
			};
		case 'expense_split':
			return {
				title: `${who(n)} je raspodelio/la račun i na vas`,
				body: e
					? [e.merchant, e.portion !== undefined && `vaš deo ${money(e.portion, e.currency)}`].filter(Boolean).join(', ')
					: undefined,
				url: expense
			};
		case 'cheque_due': {
			const c = n.cheque;
			const what = c && e ? `ček ${c.n} od ${c.count}, ${money(c.amount, e.currency)}` : '';
			return {
				title: 'Sutra se može unovčiti ček',
				body: [e?.merchant, what].filter(Boolean).join(': ') || undefined,
				url: expense
			};
		}
		case 'data_export':
			return {
				title: 'Vaši podaci su spremni',
				body: n.export?.expires_at ? `Preuzmite ih u Datotekama do ${date(n.export.expires_at)}` : 'Preuzmite ih u Datotekama',
				url: '/files#podaci'
			};
		case 'app_updated':
			return {
				title: 'Sitniš je ažuriran',
				body: n.app_version ? `Verzija ${n.app_version} je spremna. Pogledajte šta je novo.` : undefined,
				url: '/whats-new'
			};
		default:
			// A kind this version doesn't know yet.
			return { title: 'Novo obaveštenje', url: '/inbox' };
	}
}

/** The unread notifications newer than seen (an ISO time), oldest first,
 * and the newest time in list, to remember as seen. */
export function newSince(list: Notification[], seen: string): { fresh: Notification[]; latest: string } {
	let latest = seen;
	for (const n of list) if (n.created_at > latest) latest = n.created_at;

	const fresh = list.filter((n) => !n.read_at && n.created_at > seen).sort((a, b) => a.created_at.localeCompare(b.created_at));
	return { fresh, latest };
}

/** The notifications to show for fresh: each, or one summary when many. */
export function noticesFor(fresh: Notification[]): DesktopNotice[] {
	if (fresh.length <= AT_ONCE) return fresh.map(noticeFor);
	return [
		{
			title: count(fresh.length, 'novo obaveštenje', 'nova obaveštenja', 'novih obaveštenja'),
			body: 'Pogledajte ih u Obaveštenjima.',
			url: '/inbox'
		}
	];
}

/** Starts watching the inbox for userId; returns what stops it. Nothing
 * happens outside the desktop app, or with an app that can't notify. */
export function startDesktopNotifications(userId: string): () => void {
	if (!isDesktop) return () => {};

	const key = `${SEEN_KEY}.${userId}`;
	let stopped = false;
	let lastCount = -1;
	let busy = false;

	async function check() {
		if (stopped || busy || !(desktopNotifications.supported || desktopNotifications.tray)) return;
		busy = true;
		try {
			// The badge and the tray's count, whether or not notifications are on.
			await refreshUnread();
			if (!desktopNotifications.supported) return;
			const count = inbox.unread;
			const seen = storage()?.getItem(key);
			// Only when the count moved, or the first time (to start from now).
			if (seen && count === lastCount) return;
			lastCount = count;
			if (seen && count === 0) return;

			const { fresh, latest } = newSince(await listNotifications(), seen ?? '');
			storage()?.setItem(key, seen ? latest : latest || new Date().toISOString());
			// The first time on this computer: what's there already isn't news;
			// nor what came while they were off (it's marked seen all the same).
			if (!seen || !desktopNotifications.enabled) return;

			for (const n of noticesFor(fresh)) await showNotification(n);
		} catch {
			// Offline or signed out: the next check tries again.
		} finally {
			busy = false;
		}
	}

	appFeatures().then((features) => {
		desktopNotifications.supported = features.includes('notifications');
		desktopNotifications.tray = features.includes('tray');
		check();
	});
	const timer = setInterval(check, EVERY_MS);

	return () => {
		stopped = true;
		clearInterval(timer);
	};
}
