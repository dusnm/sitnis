import { describe, expect, it } from 'vitest';
import { ApiError } from './api';
import { inviteLink } from './invites';
import { fieldMessage, message } from './messages';

describe('settings helpers', () => {
	it('maps the new error codes to Serbian', () => {
		for (const code of [
			'invalid_photo',
			'photo_too_large',
			'invalid_invite',
			'invites_exhausted',
			'invite_used',
			'totp_required',
			'invalid_totp_code'
		]) {
			const text = message(new ApiError(422, 'English text', code, {}));
			expect(text).not.toBe('English text');
		}

		// A 413 without a code (e.g. from a proxy) still reads as "too large".
		expect(message(new ApiError(413, 'Request Entity Too Large', undefined, {}), 'photo')).toMatch(/prevelika/);
	});

	it("never shows the API's English text", () => {
		for (const status of [400, 403, 409, 422]) {
			expect(message(new ApiError(status, 'Some English detail.', 'some_unknown_code', {}))).not.toMatch(/English/);
		}

		for (const code of [
			'email_taken',
			'password_length',
			'invalid_totp_setup',
			'duplicate_receipt',
			'portal_unavailable'
		]) {
			expect(message(new ApiError(409, 'English', code, {}))).not.toBe('English');
		}

		expect(fieldMessage('must be a number from 1 to 500')).toBe('Neispravna vrednost.');
		expect(fieldMessage('must be 1 to 100 characters')).toMatch(/od 1 do 100/);
	});

	it('builds invite links from the site origin', () => {
		expect(inviteLink('/register?invite=abc_-1', 'https://192.168.1.12:8080')).toBe(
			'https://192.168.1.12:8080/register?invite=abc_-1'
		);
	});
});
