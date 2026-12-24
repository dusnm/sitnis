import { describe, expect, it } from 'vitest';
import { ApiError } from './api';
import { cooldownLeft, emailGated, emailMessage, gateAllows, gateRedirect, INVALID_LINK, notificationKinds } from './email';
import { fieldMessage, message } from './messages';

const me = (verified: boolean, required: boolean) => ({ id: 'u', email_verified: verified, email_required: required, is_admin: false });

describe('gate', () => {
	it('blocks only an unconfirmed address on a server that sends mail', () => {
		expect(emailGated(me(false, true))).toBe(true);
		expect(emailGated(me(true, true))).toBe(false);
		expect(emailGated(me(false, false))).toBe(false);
		expect(emailGated(null)).toBe(false);
	});

	it('keeps confirming, the mailed links and settings open', () => {
		for (const p of ['/verify-email', '/confirm-email', '/reset-password', '/settings', '/about']) expect(gateAllows(p)).toBe(true);
		for (const p of ['/home', '/expenses', '/expenses/new', '/settingsx', '/']) expect(gateAllows(p)).toBe(false);
	});

	it('redirects gated users elsewhere to /verify-email', () => {
		expect(gateRedirect('/home', me(false, true))).toBe('/verify-email');
		expect(gateRedirect('/settings', me(false, true))).toBeNull();
		expect(gateRedirect('/home', me(true, true))).toBeNull();
		expect(gateRedirect('/home', null)).toBeNull();
	});
});

describe('messages', () => {
	const err = (status: number, code: string) => new ApiError(status, 'English', code);

	it('maps the email codes', () => {
		expect(message(err(422, 'disposable_email'))).toMatch(/jednokratnu upotrebu \(npr\. mailinator\.com\)/);
		expect(message(err(422, 'invalid_link'))).toBe(INVALID_LINK);
		expect(message(err(409, 'email_disabled'))).toBe('Slanje pošte nije podešeno na serveru.');
		expect(message(err(422, 'same_email'))).toBe('To je već vaša adresa.');
		expect(message(err(403, 'email_unverified'))).toBe('Prvo potvrdite adresu e-pošte.');
	});

	it('reads some codes by screen', () => {
		expect(emailMessage(err(429, 'rate_limited'), 'resend')).toBe('Sačekajte malo pre ponovnog slanja.');
		expect(emailMessage(err(429, 'rate_limited'))).toBe(message(err(429, 'rate_limited')));
		expect(emailMessage(err(409, 'email_taken'), 'change')).toBe('Ta adresa već pripada drugom nalogu.');
		expect(emailMessage(err(401, 'invalid_credentials'), 'change')).toBe('Pogrešna lozinka.');
		expect(emailMessage(err(422, 'totp_required'), 'reset')).toMatch(/dvostepenu prijavu/);
		expect(emailMessage(new TypeError('offline'))).toMatch(/Veza sa serverom/);
	});

	it('shows a disposable address at the field', () => {
		expect(fieldMessage('disposable')).toBe(message(err(422, 'disposable_email')));
	});
});

describe('cooldownLeft', () => {
	const t = Date.parse('2026-12-08T10:00:00Z');

	it('counts down a minute from the last send', () => {
		expect(cooldownLeft(null, t)).toBe(0);
		expect(cooldownLeft(t, t)).toBe(60);
		expect(cooldownLeft(t, t + 500)).toBe(60);
		expect(cooldownLeft(t, t + 59_001)).toBe(1);
		expect(cooldownLeft(t, t + 60_000)).toBe(0);
		expect(cooldownLeft(t, t + 120_000)).toBe(0);
		expect(cooldownLeft(t, t + 1000, 5)).toBe(4);
	});
});

it('lists the three notification emails', () => {
	expect(notificationKinds.map((k) => k.key)).toEqual(['monthly_report', 'security', 'household']);
});
