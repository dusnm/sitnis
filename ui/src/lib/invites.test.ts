import { describe, expect, it } from 'vitest';
import { inviteCode, inviteLink } from './invites';

describe('invite codes', () => {
	it('takes a code as typed, without the spaces around it', () => {
		expect(inviteCode('  q3V9kZx0d2Wl7m1sTn4bYA \n')).toBe('q3V9kZx0d2Wl7m1sTn4bYA');
		expect(inviteCode('')).toBe('');
	});

	it('keeps the case: codes are case-sensitive', () => {
		expect(inviteCode('AbC-_x')).toBe('AbC-_x');
	});

	it('takes the code out of a pasted registration link', () => {
		const link = inviteLink('/register?invite=q3V9kZx0d2Wl7m1sTn4bYA', 'https://sitnis.example.com');
		expect(inviteCode(link)).toBe('q3V9kZx0d2Wl7m1sTn4bYA');
		expect(inviteCode(' http://192.168.1.12:8080/register?invite=abc_-1 ')).toBe('abc_-1');
		expect(inviteCode('/register?invite=abc')).toBe('abc');
	});

	it('leaves a link without a code as it is', () => {
		expect(inviteCode('https://sitnis.example.com/login')).toBe('https://sitnis.example.com/login');
	});
});
