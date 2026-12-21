// Stats periods: the presets the page offers and how a choice maps to the
// URL (bookmarkable) and to GET /stats.

export type PeriodKind = 'week' | 'calendar_week' | 'month' | 'calendar_month' | 'months' | 'calendar_year' | 'custom';

export interface Preset {
	id: string;
	label: string;
	period: PeriodKind;
	n?: number;
}

export const PRESETS: Preset[] = [
	{ id: '7d', label: '7 dana', period: 'week' },
	{ id: 'week', label: 'Nedelja', period: 'calendar_week' },
	{ id: '30d', label: '30 dana', period: 'month' },
	{ id: 'month', label: 'Mesec', period: 'calendar_month' },
	{ id: '3m', label: '3 meseca', period: 'months', n: 3 },
	{ id: '6m', label: '6 meseci', period: 'months', n: 6 },
	{ id: '12m', label: '12 meseci', period: 'months', n: 12 },
	{ id: 'year', label: 'Godina', period: 'calendar_year' },
	{ id: 'custom', label: 'Prilagođeno', period: 'custom' }
];

/**
 * When spending counts: when paid (a payment plan's installments on their
 * dates, with their fees), the default, or when bought (all of it on the
 * day of purchase).
 */
export type Basis = 'paid' | 'bought';

export const BASES: { id: Basis; label: string }[] = [
	{ id: 'paid', label: 'Kada je plaćeno' },
	{ id: 'bought', label: 'Kada je kupljeno' }
];

import type { Stats } from '#lib/types.ts';

/** Names the line of payment plans' fees (fees in by_category and by_group). */
export const FEES_LABEL = 'Naknade za rate';

export interface Choice {
	preset: string;
	offset: number;
	from: string;
	to: string;
	owner: string;
	basis: Basis;
}

const DEFAULT = 'month';

/** Reads the choice from the page's URL query. */
export function readChoice(sp: { get(name: string): string | null }): Choice {
	const preset = PRESETS.some((p) => p.id === sp.get('p')) ? sp.get('p')! : DEFAULT;
	const offset = Math.min(0, Math.trunc(Number(sp.get('offset')) || 0));
	const basis: Basis = sp.get('basis') === 'bought' ? 'bought' : 'paid';

	return { preset, offset, from: sp.get('from') ?? '', to: sp.get('to') ?? '', owner: sp.get('owner') ?? '', basis };
}

/** The page's URL query for a choice (defaults left out). */
export function choiceSearch(c: Choice): string {
	const sp = new URLSearchParams();
	if (c.preset !== DEFAULT) sp.set('p', c.preset);
	if (c.offset) sp.set('offset', String(c.offset));
	if (c.preset === 'custom') {
		if (c.from) sp.set('from', c.from);
		if (c.to) sp.set('to', c.to);
	}
	if (c.owner) sp.set('owner', c.owner);
	if (c.basis === 'bought') sp.set('basis', c.basis);
	const s = sp.toString();

	return s ? `?${s}` : '';
}

/** The GET /stats query for a choice; null while a custom range is incomplete. */
export function apiQuery(c: Choice): Record<string, string | number | undefined> | null {
	const p = PRESETS.find((x) => x.id === c.preset) ?? PRESETS.find((x) => x.id === DEFAULT)!;
	if (p.period === 'custom' && (!c.from || !c.to)) return null;

	return {
		period: p.period,
		n: p.n,
		offset: c.offset || undefined,
		from: p.period === 'custom' ? c.from : undefined,
		to: p.period === 'custom' ? c.to : undefined,
		owner_id: c.owner || undefined,
		basis: c.basis === 'bought' ? c.basis : undefined
	};
}

/** Change from previous to current, in whole percent; null without a base. */
export function change(current: number, previous: number): number | null {
	if (previous === 0) return null;
	return Math.round(((current - previous) / Math.abs(previous)) * 100);
}

/** A line's share of a whole, for bars split into segments. */
export interface Segment<T> {
	line: T;
	/** Between 0 and 1. */
	share: number;
	/** In whole percent, for labels. */
	percent: number;
}

/**
 * The lines with a positive total as shares of their sum, largest first;
 * lines that last() picks (e.g. uncategorized spending) go at the end.
 */
export function segments<T extends { total: number }>(lines: T[], last: (line: T) => boolean = () => false): Segment<T>[] {
	const positive = lines.filter((l) => l.total > 0);
	const sum = positive.reduce((s, l) => s + l.total, 0);
	if (sum === 0) return [];

	return positive
		.toSorted((a, b) => Number(last(a)) - Number(last(b)) || b.total - a.total)
		.map((line) => ({ line, share: line.total / sum, percent: Math.round((line.total / sum) * 100) }));
}

const utc = (opts: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat('sr-Latn-RS', { ...opts, timeZone: 'UTC' });
const dayLabel = utc({ day: 'numeric' });
const weekLabel = utc({ day: 'numeric', month: 'numeric' });
const shortMonth = utc({ month: 'short' });
const longDay = utc({ day: 'numeric', month: 'long', year: 'numeric' });
const longMonth = utc({ month: 'long', year: 'numeric' });

/** A bar of BarChart: its axis label, its long title and its amount. */
export interface TimeBar {
	label: string;
	title: string;
	value: number;
	text: string;
}

/**
 * Spending over time as BarChart's bars, one per day, week or month of
 * the report (its bucket); text formats an amount.
 */
export function timeBars(stats: Pick<Stats, 'bucket' | 'over_time'>, text: (amount: number) => string): TimeBar[] {
	return stats.over_time.map((p) => {
		const day = new Date(`${p.start}T00:00:00Z`);
		const label = stats.bucket === 'day' ? dayLabel.format(day) : stats.bucket === 'week' ? weekLabel.format(day) : shortMonth.format(day);
		const title =
			stats.bucket === 'month'
				? longMonth.format(day)
				: stats.bucket === 'week'
					? `Nedelja od ${longDay.format(day)}`
					: longDay.format(day);
		return { label, title, value: p.total, text: text(p.total) };
	});
}
