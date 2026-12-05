// The inbox (notifications such as "the monthly report is ready"), its
// unread count in the header, monthly report downloads, and push
// notifications on this device.

import { del, get, post, put } from './api';
import { monthLabel } from './format';
import type { MonthlyReport, Notification, PageMeta, PushStatus } from './types';

export const inbox = $state({ unread: 0 });

/** Reloads the unread count; quietly keeps the old one on failure. */
export async function refreshUnread(): Promise<void> {
	try {
		const { data } = await get<{ count: number }>('/notifications/unread');
		inbox.unread = data.count;
	} catch {
		// Offline or signed out: the badge stays as it was.
	}
}

export async function listNotifications(): Promise<Notification[]> {
	const { data } = await get<Notification[]>('/notifications');
	return data;
}

export async function markAllRead(): Promise<void> {
	await post('/notifications/read');
	inbox.unread = 0;
}

/** Removes a notification from the inbox; its report stays. */
export async function dismissNotification(n: Notification): Promise<void> {
	await del(`/notifications/${n.id}`);
	if (!n.read_at) await refreshUnread();
}

/** A page of the user's reports, newest first, and how many there are. */
export async function listReports(limit: number, offset = 0): Promise<{ data: MonthlyReport[]; meta: PageMeta }> {
	const { data, meta } = await get<MonthlyReport[]>('/monthly-reports', { query: { limit, offset: offset || undefined } });
	return { data, meta: meta ?? { total: data.length, limit, offset } };
}

/** "novembar 2026." for a report's month. */
export const reportMonth = (r: MonthlyReport) => monthLabel(r.month + 'T12:00:00Z');

const fileName = (r: MonthlyReport) => `sitnis-${r.month.slice(0, 7)}.pdf`;

async function reportFile(r: MonthlyReport): Promise<File> {
	// The API needs the session token, which a plain link can't send.
	const { data } = await get<Blob>(`/monthly-reports/${r.id}/pdf`, { blob: true });
	return new File([data], fileName(r), { type: 'application/pdf' });
}

/** Saves the report's PDF to the device. */
export async function downloadReport(r: MonthlyReport): Promise<void> {
	const file = await reportFile(r);
	const url = URL.createObjectURL(file);
	const a = document.createElement('a');
	a.href = url;
	a.download = file.name;
	document.body.append(a);
	a.click();
	a.remove();
	setTimeout(() => URL.revokeObjectURL(url), 60_000);
}

/** Whether the device can hand a PDF to another app (phones). */
export function canShareFiles(): boolean {
	if (typeof navigator === 'undefined' || !navigator.canShare) return false;
	const probe = new File([''], 'x.pdf', { type: 'application/pdf' });
	return navigator.canShare({ files: [probe] });
}

/** Opens the share sheet with the report's PDF (to open or send it). */
export async function shareReport(r: MonthlyReport): Promise<void> {
	const file = await reportFile(r);
	try {
		await navigator.share({ files: [file], title: `Sitniš: izveštaj za ${reportMonth(r)}` });
	} catch (err) {
		// Closing the share sheet is not an error.
		if ((err as DOMException)?.name !== 'AbortError') throw err;
	}
}

// Push notifications on this device.

/** Whether this browser can receive push notifications at all. */
export function pushSupported(): boolean {
	return (
		typeof window !== 'undefined' &&
		'serviceWorker' in navigator &&
		'PushManager' in window &&
		'Notification' in window
	);
}

export async function pushStatus(): Promise<PushStatus> {
	const { data } = await get<PushStatus>('/push');
	return data;
}

/** The VAPID key, base64url, as the bytes PushManager wants. */
function keyBytes(b64url: string): Uint8Array<ArrayBuffer> {
	const b64 = b64url.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - (b64url.length % 4)) % 4);
	const raw = atob(b64);
	const out = new Uint8Array(raw.length);
	for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);

	return out;
}

export class PushDenied extends Error {}

/** Asks for permission (call from a click) and subscribes this device. */
export async function enablePush(publicKey: string): Promise<void> {
	const permission = await Notification.requestPermission();
	if (permission !== 'granted') {
		throw new PushDenied('Pregledač ne dozvoljava obaveštenja za Sitniš. Dozvolite ih u podešavanjima sajta, pa pokušajte ponovo.');
	}

	const reg = await navigator.serviceWorker.ready;
	let sub = await reg.pushManager.getSubscription();
	if (sub) {
		// Subscribed with another server key (e.g. after it changed): renew.
		const current = sub.options.applicationServerKey;
		const want = keyBytes(publicKey);
		const same = current && new Uint8Array(current).every((b, i) => b === want[i]) && current.byteLength === want.length;
		if (!same) {
			await sub.unsubscribe();
			sub = null;
		}
	}

	// Browsers without a push service (some Chromium builds) never answer.
	sub ??= await Promise.race([
		reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(publicKey) }),
		new Promise<never>((_, reject) =>
			setTimeout(() => reject(new PushDenied('Pregledač nije uspeo da se prijavi za obaveštenja. Pokušajte u Chromeu, Firefoxu, Edgeu ili Safariju.')), 20_000)
		)
	]);
	await put('/push/subscription', sub.toJSON());
}

/** Unsubscribes this device. */
export async function disablePush(): Promise<void> {
	await del('/push/subscription');
	await forgetPush();
}

/** Drops this browser's subscription (signing out: the server already has). */
export async function forgetPush(): Promise<void> {
	if (!pushSupported()) return;
	try {
		const reg = await navigator.serviceWorker.getRegistration();
		await (await reg?.pushManager.getSubscription())?.unsubscribe();
	} catch {
		// Nothing to undo.
	}
}
