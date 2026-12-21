import { describe, expect, it } from 'vitest';
import { isPortalLink, splitJournal } from './receiptPrint';

describe('splitJournal', () => {
	it('puts the QR code above the closing line', () => {
		const j = '=== ФИСКАЛНИ РАЧУН ===\r\nХлеб\r\n========\r\n======== КРАЈ ФИСКАЛНОГ РАЧУНА =========\r\n';
		expect(splitJournal(j)).toEqual({
			before: '=== ФИСКАЛНИ РАЧУН ===\nХлеб\n========',
			after: '======== КРАЈ ФИСКАЛНОГ РАЧУНА ========='
		});
	});

	it('puts it last without a closing line', () => {
		expect(splitJournal('a\nb\n')).toEqual({ before: 'a\nb', after: '' });
	});
});

describe('isPortalLink', () => {
	it('takes only the portal verification links', () => {
		expect(isPortalLink('https://suf.purs.gov.rs/v/?vl=A1o4')).toBe(true);
		expect(isPortalLink('https://suf.purs.gov.rs/v/')).toBe(false);
		expect(isPortalLink('http://suf.purs.gov.rs/v/?vl=A1o4')).toBe(false);
		expect(isPortalLink('https://example.org/v/?vl=A1o4')).toBe(false);
		expect(isPortalLink(undefined)).toBe(false);
		expect(isPortalLink('not a link')).toBe(false);
	});
});
