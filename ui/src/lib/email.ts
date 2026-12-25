// Email in the UI: the gate that keeps an unconfirmed account on
// /verify-email, the messages of the email endpoints, and the wait between
// resends.

import { ApiError } from './api';
import { message } from './messages';
import type { AppNotifications, EmailNotifications, Me } from './types';

/** Where an unconfirmed account may go: confirming, the links from mail, settings (its allowed parts). */
const gateOpen = ['/verify-email', '/confirm-email', '/reset-password', '/settings', '/about', '/privacy'];

/** Whether the user must confirm their address before using the app. Unknown (null) is not. */
export function emailGated(me: Me | null | undefined): boolean {
	return !!me && me.email_required && !me.email_verified;
}

/** Whether a page is open to an unconfirmed account. */
export function gateAllows(path: string): boolean {
	return gateOpen.some((p) => path === p || path.startsWith(p + '/'));
}

/** Where to send the user instead of path, or null to stay. */
export function gateRedirect(path: string, me: Me | null | undefined): string | null {
	return emailGated(me) && !gateAllows(path) ? '/verify-email' : null;
}

export const INVALID_LINK = 'Link nije važeći, istekao je ili je već iskorišćen.';

/** The neutral answer to a forgotten password: it never tells whether the account exists. */
export const FORGOT_SENT = 'Ako nalog sa tom adresom postoji, poslali smo link za promenu lozinke.';

/** The screen an email error is shown on; some codes read differently there. */
export type EmailContext = 'resend' | 'change' | 'confirm' | 'reset' | 'forgot';

/** A Serbian message for an email endpoint's error. */
export function emailMessage(err: unknown, context?: EmailContext): string {
	const code = err instanceof ApiError ? err.code : undefined;
	switch (code) {
		case 'rate_limited':
			return context === 'resend' ? 'Sačekajte malo pre ponovnog slanja.' : message(err);
		case 'email_taken':
			return context === 'change' || context === 'confirm' ? 'Ta adresa već pripada drugom nalogu.' : message(err);
		case 'invalid_credentials':
			if (context === 'change') return 'Pogrešna lozinka.';
			if (context === 'reset') return 'Kod nije ispravan. Proverite da je sat na telefonu tačan.';
			return message(err);
		case 'totp_required':
			return context === 'reset'
				? 'Nalog ima dvostepenu prijavu: unesite i kod iz aplikacije za autentifikaciju.'
				: message(err);
		default:
			return message(err);
	}
}

/** The wait between resends of the confirmation link, in seconds. */
export const RESEND_WAIT = 60;

/** Whole seconds left before another resend, 0 when it may go now. */
export function cooldownLeft(sentAt: number | null, now: number, wait = RESEND_WAIT): number {
	if (sentAt === null) return 0;
	return Math.max(0, Math.ceil((sentAt + wait * 1000 - now) / 1000));
}

/** The optional in-app notifications, in the settings' order. */
export const appNotificationKinds: { key: keyof AppNotifications; label: string; help: string }[] = [
	{
		key: 'monthly_report',
		label: 'Mesečni izveštaj',
		help: 'Prvog u mesecu, kada izveštaj za prošli mesec stigne u Datoteke.'
	},
	{
		key: 'expense_assigned',
		label: 'Troškovi koje drugi dodaju za vas',
		help: 'Kada neko iz domaćinstva doda trošak na vaše ime, preda vam svoj ili raspodeli račun i na vas.'
	},
	{
		key: 'cheque_due',
		label: 'Podsetnik dan pre nego što se ček može unovčiti',
		help: 'Ujutru, dan pre datuma na čeku iz vašeg plana plaćanja na rate.'
	}
];

/** The notification emails, in the settings' order. */
export const notificationKinds: { key: keyof EmailNotifications; label: string; help: string }[] = [
	{
		key: 'monthly_report',
		label: 'Mesečni izveštaj (PDF u prilogu)',
		help: 'Prvog u mesecu, sa ukupnim troškovima i izveštajem u prilogu.'
	},
	{
		key: 'security',
		label: 'Bezbednosna upozorenja',
		help: 'Nova prijava, promena lozinke ili dvostepene potvrde.'
	},
	{
		key: 'household',
		label: 'Promene u domaćinstvu',
		help: 'Kada se neko pridruži domaćinstvu ili vas ukloni iz njega.'
	}
];
