// Formatting for Serbian (Latin): amounts from minor units, dates in
// Belgrade time.

const LOCALE = 'sr-Latn-RS';
const ZONE = 'Europe/Belgrade';

const moneyFormats = new Map<string, Intl.NumberFormat>();

// ISO 4217 decimal places that aren't 2 (as models.MinorUnits on the server).
const MINOR_UNITS: Record<string, number> = {
	BIF: 0,
	CLP: 0,
	DJF: 0,
	GNF: 0,
	ISK: 0,
	JPY: 0,
	KMF: 0,
	KRW: 0,
	PYG: 0,
	RWF: 0,
	UGX: 0,
	UYI: 0,
	VND: 0,
	VUV: 0,
	XAF: 0,
	XOF: 0,
	XPF: 0,
	BHD: 3,
	IQD: 3,
	JOD: 3,
	KWD: 3,
	LYD: 3,
	OMR: 3,
	TND: 3
};

/** How many decimal places a currency's amounts have. */
export const minorUnits = (currency: string): number => MINOR_UNITS[currency] ?? 2;

/** The currencies amounts can be shown in (the server's models.ReportCurrencies). */
export const DISPLAY_CURRENCIES = ['RSD', 'EUR', 'USD', 'CHF', 'GBP'] as const;

const currencyNames = new Intl.DisplayNames(LOCALE, { type: 'currency' });

/** "evro" for EUR, in Serbian. */
export const currencyName = (code: string) => currencyNames.of(code) ?? code;

function moneyFormat(currency: string): Intl.NumberFormat {
	let f = moneyFormats.get(currency);
	if (!f) {
		const digits = minorUnits(currency);
		f = new Intl.NumberFormat(LOCALE, {
			style: 'currency',
			currency,
			minimumFractionDigits: digits,
			maximumFractionDigits: digits
		});
		moneyFormats.set(currency, f);
	}

	return f;
}

/** 345600 RSD para → "3.456,00 RSD". */
export function money(minor: number, currency = 'RSD'): string {
	return moneyFormat(currency).format(minor / 10 ** minorUnits(currency));
}

/**
 * The same as money(), in two parts, for a big total with a smaller
 * currency: { number: "3.456,00", currency: "RSD", before: false }; before
 * is set where the locale writes the currency first.
 */
export function moneyParts(minor: number, currency = 'RSD'): { number: string; currency: string; before: boolean } {
	const parts = moneyFormat(currency).formatToParts(minor / 10 ** minorUnits(currency));
	const at = parts.findIndex((p) => p.type === 'currency');
	const number = parts
		.filter((p) => p.type !== 'currency')
		.map((p) => p.value)
		.join('')
		.trim();
	const firstDigit = parts.findIndex((p) => p.type === 'integer');

	return { number, currency: at >= 0 ? parts[at].value : currency, before: at >= 0 && at < firstDigit };
}

/** Parses "1.234,56" or "1234.56" into minor units; null when invalid. */
export function parseMoney(s: string): number | null {
	let t = s.trim().replace(/\s/g, '');
	if (!t) return null;
	if (t.includes(',')) t = t.replace(/\./g, '').replace(',', '.');
	if (!/^-?\d+(\.\d{1,2})?$/.test(t)) return null;

	return Math.round(Number(t) * 100);
}

const day = new Intl.DateTimeFormat(LOCALE, { day: 'numeric', month: 'long', year: 'numeric', timeZone: ZONE });
const dayTime = new Intl.DateTimeFormat(LOCALE, {
	day: 'numeric',
	month: 'long',
	year: 'numeric',
	hour: '2-digit',
	minute: '2-digit',
	timeZone: ZONE
});
const month = new Intl.DateTimeFormat(LOCALE, { month: 'long', year: 'numeric', timeZone: ZONE });
const keyFormat = new Intl.DateTimeFormat('en-CA', { year: 'numeric', month: '2-digit', timeZone: ZONE });
const dayKeyFormat = new Intl.DateTimeFormat('en-CA', { year: 'numeric', month: '2-digit', day: '2-digit', timeZone: ZONE });

export const date = (iso: string) => day.format(new Date(iso));
export const dateTime = (iso: string) => dayTime.format(new Date(iso));
export const monthLabel = (iso: string) => month.format(new Date(iso));
/** "2026-11" for grouping by month in Belgrade time. */
export const monthKey = (iso: string) => keyFormat.format(new Date(iso)).slice(0, 7);
/** "2026-11-27": the day in Belgrade of a timestamp; a date stays as is. */
export const dayKey = (iso: string) => (/^\d{4}-\d{2}-\d{2}$/.test(iso) ? iso : dayKeyFormat.format(new Date(iso)));

const qty = new Intl.NumberFormat(LOCALE, { maximumFractionDigits: 3 });
/** 1500 → "1,5". */
export const quantity = (milli: number) => qty.format(milli / 1000);

/** A date-time input's value ("2026-11-28T19:15") in Belgrade time, from ISO. */
export function toLocalInput(iso: string): string {
	const parts = new Intl.DateTimeFormat('en-CA', {
		year: 'numeric',
		month: '2-digit',
		day: '2-digit',
		hour: '2-digit',
		minute: '2-digit',
		hourCycle: 'h23',
		timeZone: ZONE
	}).formatToParts(new Date(iso));
	const p = Object.fromEntries(parts.map((x) => [x.type, x.value]));

	return `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}`;
}

/** A date-time input's value ("2026-11-28T19:15"), read as Belgrade time, as ISO in UTC. */
export function fromLocalInput(value: string): string {
	const [d, t = '00:00'] = value.split('T');
	const [y, mo, da] = d.split('-').map(Number);
	const [h, mi] = t.split(':').map(Number);
	const wall = Date.UTC(y, mo - 1, da, h, mi);

	// Belgrade's offset at that moment; checked twice around DST changes.
	const offset = (ms: number) => Date.parse(`${toLocalInput(new Date(ms).toISOString())}Z`) - ms;
	let ms = wall - offset(wall);
	ms = wall - offset(ms);

	return new Date(ms).toISOString();
}

/** Initials of a display name, for small avatars. */
export function initials(name: string): string {
	return name
		.split(/\s+/)
		.filter(Boolean)
		.slice(0, 2)
		.map((w) => w[0]!.toUpperCase())
		.join('');
}

/**
 * A Serbian count with the noun's right form: 1 stavka, 2–4 stavke,
 * 5+ stavki (and 11–14 stavki).
 */
export function count(n: number, one: string, few: string, many: string): string {
	const d = Math.abs(n) % 10;
	const dd = Math.abs(n) % 100;
	const word = d === 1 && dd !== 11 ? one : d >= 2 && d <= 4 && (dd < 12 || dd > 14) ? few : many;

	return `${n} ${word}`;
}

/** A device in one line, e.g. "Firefox 133 · Linux" or "Sitniš 1.2.0 · Pixel 8, Android 16". */
export function deviceLabel(c: {
	app?: string;
	app_version?: string;
	browser?: string;
	browser_version?: string;
	os?: string;
	os_version?: string;
	device_model?: string;
}): string {
	const join = (...parts: (string | undefined)[]) => parts.filter(Boolean).join(' ');
	let what = join(c.app === 'Sitnis' ? 'Sitniš' : c.app, c.app_version);
	if (!what) what = join(c.browser, c.browser_version);
	const where = [c.device_model, join(c.os, c.os_version)].filter(Boolean).join(', ');

	return [what, where].filter(Boolean).join(' · ') || 'Nepoznat uređaj';
}

// Date fields in Serbian. Browsers draw <input type="date"> in their own
// locale (e.g. dd/mm/yyyy), so date fields are text in the format Intl
// gives for sr-Latn-RS: "2. 12. 2026." (day. month. year.), times 24-hour.
const shortDate = new Intl.DateTimeFormat(LOCALE, { dateStyle: 'short', timeZone: 'UTC' });

/** "2026-12-02" → "2. 12. 2026."; "" for an empty or invalid date. */
export function dateText(isoDate: string): string {
	const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(isoDate);
	if (!m) return '';
	return shortDate.format(new Date(Date.UTC(+m[1], +m[2] - 1, +m[3])));
}

/** The date fields' placeholder, in the order and with the separators Intl uses: "dd. mm. gggg.". */
export const DATE_PLACEHOLDER = shortDate
	.formatToParts(new Date(Date.UTC(2026, 11, 2)))
	.map((p) => ({ day: 'dd', month: 'mm', year: 'gggg' })[p.type as 'day' | 'month' | 'year'] ?? p.value)
	.join('');

/**
 * Reads a date typed the Serbian way: day, month and year separated by
 * dots (spaces and the final dot optional), or by / or -; "2.12.2026",
 * "02. 12. 2026." → "2026-12-02". null when it isn't a real date.
 */
export function parseDateText(s: string): string | null {
	const m = /^\s*(\d{1,2})\s*[./-]\s*(\d{1,2})\s*[./-]\s*(\d{4})\s*\.?\s*$/.exec(s);
	if (!m) return null;
	const [day, month, year] = [+m[1], +m[2], +m[3]];
	const d = new Date(Date.UTC(year, month - 1, day));
	if (d.getUTCFullYear() !== year || d.getUTCMonth() !== month - 1 || d.getUTCDate() !== day) return null;

	return d.toISOString().slice(0, 10);
}

/** Reads a 24-hour time: "9:05", "09.05", "0905" → "09:05"; null when invalid. */
export function parseTimeText(s: string): string | null {
	const m = /^\s*(\d{1,2})\s*[:.]?\s*(\d{2})\s*(h)?\s*$/.exec(s);
	if (!m || +m[1] > 23 || +m[2] > 59) return null;

	return `${m[1].padStart(2, '0')}:${m[2]}`;
}

/** Month names and Monday-first weekday names for calendars, from Intl. */
export const calendarNames = {
	month: (year: number, month: number) =>
		new Intl.DateTimeFormat(LOCALE, { month: 'long', year: 'numeric', timeZone: 'UTC' }).format(
			new Date(Date.UTC(year, month, 1))
		),
	// 2026-11-30 is a Monday.
	weekdays: Array.from({ length: 7 }, (_, i) =>
		new Intl.DateTimeFormat(LOCALE, { weekday: 'short', timeZone: 'UTC' }).format(new Date(Date.UTC(2026, 10, 30 + i)))
	),
	weekdaysLong: Array.from({ length: 7 }, (_, i) =>
		new Intl.DateTimeFormat(LOCALE, { weekday: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(2026, 10, 30 + i)))
	)
};
