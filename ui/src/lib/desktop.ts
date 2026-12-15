// The Sitniš desktop app (desktop/, Tauri): a window that opens the user's
// own Sitniš server, so this UI runs inside it. The app adds
// "SitnisDesktop/<version>" to the user agent, and lets this origin call
// its commands: forget_server (back to its connect screen, to pick another
// server), app_info, and show_notification (a system notification) for apps
// whose app_info lists "notifications". Older apps, or a page opened in a
// normal browser, lack some or all; everything here then reports nothing.

/** What the app's app_info command returns. */
export interface AppInfo {
	version: string;
	platform: 'linux' | 'macos' | 'windows';
	/** What the app can do beyond the first release, e.g. "notifications". */
	features?: string[];
}

interface TauriInternals {
	invoke<T>(cmd: string, args?: Record<string, unknown>): Promise<T>;
}

const agent = typeof navigator !== 'undefined' ? navigator.userAgent : '';

/** The desktop app's version in a user agent, or null when it isn't the app. */
export function desktopVersionIn(ua: string): string | null {
	return /SitnisDesktop\/([^\s;)]+)/.exec(ua)?.[1] ?? null;
}

/** Running inside the desktop app. */
export const isDesktop = desktopVersionIn(agent) !== null;

/** The desktop app's version, from its user agent; null in a browser. */
export function desktopVersion(): string | null {
	return desktopVersionIn(agent);
}

function internals(): TauriInternals | null {
	if (typeof window === 'undefined') return null;
	const t = (window as unknown as { __TAURI_INTERNALS__?: Partial<TauriInternals> }).__TAURI_INTERNALS__;

	return typeof t?.invoke === 'function' ? (t as TauriInternals) : null;
}

/** The desktop app lets this page call its commands. */
export function canInvoke(): boolean {
	return internals() !== null;
}

/** Calls a desktop app command; null when there is no app to call. */
export async function desktopInvoke<T>(cmd: string, args?: Record<string, unknown>): Promise<T | null> {
	const t = internals();
	if (!t) return null;

	return t.invoke<T>(cmd, args);
}

/** The app's version and platform; null when it can't be asked. */
export async function appInfo(): Promise<AppInfo | null> {
	try {
		return await desktopInvoke<AppInfo>('app_info');
	} catch {
		return null;
	}
}

/** Back to the app's connect screen, to pick another server. */
export async function forgetServer(): Promise<void> {
	await desktopInvoke('forget_server');
}

/** The app shows system notifications for this page (show_notification). */
export async function canNotify(): Promise<boolean> {
	return (await appFeatures()).includes('notifications');
}

/** What the app can do beyond the first release; none outside the app. */
export async function appFeatures(): Promise<string[]> {
	return (await appInfo())?.features ?? [];
}

/** Tells the app's tray menu the unread count and whether system
 * notifications are on (null: they can't be shown). */
export async function updateTray(unread: number, notifications: boolean | null): Promise<void> {
	try {
		await desktopInvoke('update_tray', { unread: Math.max(0, Math.floor(unread)), notifications });
	} catch {
		// An app without a tray menu.
	}
}

/** What a system notification says, and the page a click on it opens. */
export interface DesktopNotice {
	title: string;
	body?: string;
	/** A page of this server, e.g. "/inbox". */
	url?: string;
}

/** Shows a system notification; false when the app didn't (its window is
 * in front, or it can't). */
export async function showNotification(n: DesktopNotice): Promise<boolean> {
	try {
		return (await desktopInvoke<boolean>('show_notification', { title: n.title, body: n.body, url: n.url })) ?? false;
	} catch {
		return false;
	}
}

/** A sitnis:// link that opens url, a page of this server, in the desktop
 * app: sitnis://<host>/<path>, which the app reads back (desktop
 * links.rs). For browsers, to hand a page over to the app. */
export function appLink(url: { host: string; pathname: string; search: string; hash: string }): string {
	return `sitnis://${url.host}${url.pathname}${url.search}${url.hash}`;
}

/** Whether a session's client is the desktop app (on any computer). */
export function isDesktopClient(c: { app?: string; device?: string }): boolean {
	return c.app === 'Sitnis' && c.device === 'computer';
}

/** A computer's browser, not a phone's or tablet's: where the desktop app
 * may be installed. */
export const onComputer = !isDesktop && agent !== '' && !/Android|iPhone|iPad|Mobile/i.test(agent);
