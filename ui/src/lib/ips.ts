// NBS IPS QR codes: the payment codes on bills, payment slips and at
// points of sale ("K:PR|V:01|C:1|R:…|N:…|I:RSD3596,13|SF:189|S:…|RO:…").
// Only what an expense needs is read: the payee, the amount and the
// purpose. Accounts, payment codes, models and references are ignored.

export interface IpsPayment {
	/** The payee's name, the first line of N (the rest is the address). */
	merchant: string;
	/** Svrha uplate, or "Uplata" when the code has none. */
	purpose: string;
	/** In minor units; null when the code leaves it to the payer. */
	amount: number | null;
	currency: string;
}

// PR: issued by the payee (bills); PT: at a point of sale; EK: online.
// PK is the payer's own code, with no payee to record.
const KINDS = ['PR', 'PT', 'EK'];

/** Reads an NBS IPS QR code; null when the text isn't one this app takes. */
export function parseIps(text: string): IpsPayment | null {
	const tags = new Map<string, string>();
	for (const part of text.trim().split('|')) {
		const i = part.indexOf(':');
		if (i < 1) return null;
		const tag = part.slice(0, i).trim().toUpperCase();
		if (!tags.has(tag)) tags.set(tag, part.slice(i + 1));
	}

	if (!KINDS.includes(tags.get('K')?.trim() ?? '') || tags.get('V')?.trim() !== '01') return null;

	const merchant = (tags.get('N') ?? '').split(/\r?\n/)[0].trim();
	if (!merchant) return null;

	let amount: number | null = null;
	let currency = 'RSD';
	const m = /^([A-Z]{3})(\d+)(?:,(\d{0,2}))?$/.exec((tags.get('I') ?? '').trim());
	if (m) {
		currency = m[1];
		const minor = Number(m[2]) * 100 + Number((m[3] ?? '').padEnd(2, '0'));
		amount = minor > 0 ? minor : null;
	}

	return { merchant, purpose: tags.get('S')?.trim() || 'Uplata', amount, currency };
}

// Taxonomy codes (pkg/taxonomy) a payee's name suggests.
const UTILITIES = 38; // Komunalije i režije
const TELECOM = 37; // Telefon i internet

// Whole words of the payee's name, uppercase and without diacritics.
const SUGGESTIONS: [RegExp, number][] = [
	[/\b(EPS|ELEKTROPRIVREDA|ELEKTRODISTRIBUCIJA|ELEKTRANE|INFOSTAN|VODOVOD\w*|KANALIZACIJ\w*|TOPLAN\w*|TOPLOVOD\w*|CISTOC\w*|SRBIJAGAS|GAS|KOMUNALN\w*|STAMBENA ZAJEDNICA|UPRAVNIK\w*)\b/, UTILITIES],
	[/\b(TELEKOM|MTS|YETTEL|TELENOR|A1|SBB|ORION|SUPERNOVA|KABLOVSK\w*)\b/, TELECOM],
	// A public utility company (JKP), but not parking or city transport.
	[/^(?!.*\b(PARKING|GSP|PREVOZ)\b).*\bJKP\b/, UTILITIES]
];

/** The taxonomy code a payee's name suggests (bills: utilities, phone and internet); null when none. */
export function suggestCode(merchant: string): number | null {
	const name = merchant
		.normalize('NFD')
		.replace(/[̀-ͯ]/g, '')
		.replace(/đ/gi, 'dj')
		.toUpperCase();
	return SUGGESTIONS.find(([re]) => re.test(name))?.[1] ?? null;
}
