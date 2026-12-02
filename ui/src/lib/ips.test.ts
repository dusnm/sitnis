import { describe, expect, it } from 'vitest';
import { parseIps, suggestCode } from './ips';

// Synthetic codes in the shape of the NBS example; no real accounts.
const bill =
	'K:PR|V:01|C:1|R:845000000000000099|N:JP PRIMER BEOGRAD\r\nGLAVNA 1\r\n11000 BEOGRAD|I:RSD3596,13|SF:189|S:UPLATA PO RAČUNU ZA STRUJU|RO:97000000000000000000';

describe('parseIps', () => {
	it('reads the payee, amount and purpose', () => {
		expect(parseIps(bill)).toEqual({ merchant: 'JP PRIMER BEOGRAD', purpose: 'UPLATA PO RAČUNU ZA STRUJU', amount: 359613, currency: 'RSD' });
		expect(parseIps(`  ${bill.replaceAll('\r\n', '\n')}\n`)?.merchant).toBe('JP PRIMER BEOGRAD');
	});

	it('reads amounts with fewer decimals', () => {
		const amount = (i: string) => parseIps(`K:PR|V:01|C:1|R:1|N:X|I:${i}|SF:289`)?.amount;
		expect(amount('RSD100,')).toBe(10000);
		expect(amount('RSD100')).toBe(10000);
		expect(amount('RSD0,5')).toBe(50);
		expect(amount('RSD1,05')).toBe(105);
	});

	it('leaves an amount it does not have to the payer', () => {
		expect(parseIps('K:PR|V:01|C:1|R:1|N:X|SF:289')?.amount).toBeNull();
		expect(parseIps('K:PR|V:01|C:1|R:1|N:X|I:RSD0,00|SF:289')?.amount).toBeNull();
		expect(parseIps('K:PR|V:01|C:1|R:1|N:X|I:RSD12.50|SF:289')?.amount).toBeNull();
	});

	it('names a payment without a purpose', () => {
		expect(parseIps('K:PT|V:01|C:1|R:1|N:Prodavnica|I:RSD10,00|M:5411')?.purpose).toBe('Uplata');
	});

	it('keeps colons in values', () => {
		expect(parseIps('K:EK|V:01|C:1|R:1|N:Shop|I:RSD10,00|S:Porudžbina br: 12')?.purpose).toBe('Porudžbina br: 12');
	});

	it('refuses what is not a payee code', () => {
		for (const bad of [
			bill.replace('K:PR', 'K:PK'),
			bill.replace('V:01', 'V:02'),
			'K:PR|V:01|C:1|R:1|I:RSD10,00',
			'https://suf.purs.gov.rs/v/?vl=A',
			'not a code',
			''
		]) {
			expect(parseIps(bad), bad).toBeNull();
		}
	});
});

describe('suggestCode', () => {
	it('files bills by payee', () => {
		for (const [payee, code] of [
			['JP EPS BEOGRAD', 38],
			['JKP INFOSTAN TEHNOLOGIJE', 38],
			['JKP Beogradski vodovod i kanalizacija', 38],
			['JKP Beogradske elektrane', 38],
			['JKP Gradska čistoća', 38],
			['Srbijagas', 38],
			['Stambena zajednica Glavna 1', 38],
			['JKP Toplana Novi Sad', 38],
			['Telekom Srbija a.d.', 37],
			['YETTEL DOO', 37],
			['A1 Srbija d.o.o.', 37],
			['SBB d.o.o.', 37]
		] as const) {
			expect(suggestCode(payee), payee).toBe(code);
		}
	});

	it('leaves the rest alone', () => {
		for (const payee of ['JKP Parking servis', 'JKP GSP Beograd', 'PEPSI DOO', 'MAXI', 'Gasprom pumpa', 'Prodavnica A12']) {
			expect(suggestCode(payee), payee).toBeNull();
		}
	});
});
