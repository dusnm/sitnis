import { describe, expect, it } from 'vitest';
import { confirmsDeletion } from './account';

describe('confirmsDeletion', () => {
	it('takes the phrase exactly', () => {
		expect(confirmsDeletion('obriši moj nalog')).toBe(true);
	});

	it('ignores case and spaces around it', () => {
		expect(confirmsDeletion('  Obriši Moj Nalog ')).toBe(true);
		expect(confirmsDeletion('OBRIŠI MOJ NALOG')).toBe(true);
	});

	it('needs the š', () => {
		expect(confirmsDeletion('obrisi moj nalog')).toBe(false);
	});

	it('refuses anything else', () => {
		expect(confirmsDeletion('')).toBe(false);
		expect(confirmsDeletion('obriši moj')).toBe(false);
		expect(confirmsDeletion('obriši  moj nalog')).toBe(false);
		expect(confirmsDeletion('obriši moj nalog!')).toBe(false);
	});
});
