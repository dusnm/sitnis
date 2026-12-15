// Subscriptions (/subscriptions): recurring payments that become an
// expense every period until cancelled. The server charges them; this
// names their periods and previews what they cost, the way it does (see
// pkg/subscription).

import { get } from './api';
import { count, dateText } from './format';
import type { Subscription, SubscriptionPeriod } from './types';

export const MIN_MONTHS = 2;
export const MAX_MONTHS = 24;

/** The periods, in the form's order. */
export const periods: { period: SubscriptionPeriod; label: string }[] = [
	{ period: 'weekly', label: 'Nedeljno' },
	{ period: 'monthly', label: 'Mesečno' },
	{ period: 'months', label: 'Na N meseci' },
	{ period: 'yearly', label: 'Godišnje' }
];

/** "nedeljno", "mesečno", "na 3 meseca", "na 6 meseci", "godišnje". */
export function periodLabel(period: SubscriptionPeriod, months?: number): string {
	switch (period) {
		case 'weekly':
			return 'nedeljno';
		case 'monthly':
			return 'mesečno';
		case 'yearly':
			return 'godišnje';
		default:
			return `na ${count(months ?? MIN_MONTHS, 'mesec', 'meseca', 'meseci')}`;
	}
}

/** What one charge costs a month, in minor units, rounded half up like the server. */
export function monthlyEquivalent(amount: number, period: SubscriptionPeriod, months?: number): number {
	let num = amount;
	let den = 1;
	if (period === 'weekly') {
		num *= 52;
		den = 12;
	} else if (period === 'yearly') {
		den = 12;
	} else if (period === 'months') {
		den = Math.max(months ?? 1, 1);
	}

	return Math.floor((2 * num + den) / (2 * den));
}

/** "danas", "sutra" or the date, "15. 1. 2027.". */
export function dayText(iso: string, today: string): string {
	if (iso === today) return 'danas';
	const tomorrow = new Date(`${today}T00:00:00Z`);
	tomorrow.setUTCDate(tomorrow.getUTCDate() + 1);
	if (iso === tomorrow.toISOString().slice(0, 10)) return 'sutra';

	return dateText(iso);
}

/** "mesečno · sledeća naplata 15. 1. 2027.", or "mesečno · otkazana" for a cancelled one. */
export function subscriptionLine(s: Subscription, today: string): string {
	const what = periodLabel(s.period, s.months);
	if (s.cancelled_at) return `${what} · otkazana`;

	return `${what} · sledeća naplata ${dayText(s.next_due_on, today)}`;
}

/** The last day of the month of today, "2026-12-31". */
export function monthEnd(today: string): string {
	const [y, m] = today.split('-').map(Number) as [number, number];

	return new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10);
}

/**
 * How many times an active subscription is still charged this month,
 * from next_due_on to the month's end: several for a weekly one, at most
 * one otherwise (the next falls a month or more later).
 */
export function chargesThisMonth(s: Subscription, today: string): number {
	if (s.cancelled_at) return 0;
	const end = monthEnd(today);
	const next = s.next_due_on < today ? today : s.next_due_on;
	if (next > end) return 0;
	if (s.period !== 'weekly') return 1;

	const days = (Date.parse(`${end}T00:00:00Z`) - Date.parse(`${next}T00:00:00Z`)) / 86400000;

	return Math.floor(days / 7) + 1;
}

/** By currency, the largest monthly cost first: what's still charged this month and what they cost a month. */
export function subscriptionSums(list: Subscription[], today: string): { currency: string; thisMonth: number; monthly: number }[] {
	const sums = new Map<string, { currency: string; thisMonth: number; monthly: number }>();
	for (const s of list) {
		if (s.cancelled_at) continue;
		let sum = sums.get(s.currency);
		if (!sum) {
			sum = { currency: s.currency, thisMonth: 0, monthly: 0 };
			sums.set(s.currency, sum);
		}

		sum.thisMonth += chargesThisMonth(s, today) * s.amount;
		sum.monthly += s.monthly_amount;
	}

	return [...sums.values()].sort((a, b) => b.monthly - a.monthly);
}

/** Whether any of them is still waiting for its icon. */
export const iconsPending = (list: Subscription[]) => list.some((s) => s.icon_status === 'pending');

// Icons as blob: URLs, like profile photos (lib/avatars.ts): they need
// the session token, which an <img> can't send.
const icons = new Map<string, { version: string; url: Promise<string | null> }>();

/** A blob: URL for the subscription's icon at version, or null when it can't be had. */
export function iconURL(id: string, version?: string): Promise<string | null> {
	if (!version) return Promise.resolve(null);

	const hit = icons.get(id);
	if (hit?.version === version) return hit.url;

	hit?.url.then((u) => u && URL.revokeObjectURL(u));

	const url = get<Blob>(`/subscriptions/${id}/icon`, { blob: true, query: { v: version } })
		.then(({ data }) => URL.createObjectURL(data))
		.catch(() => null);
	icons.set(id, { version, url });

	return url;
}

/** The site's host for showing, "netflix.com" for "https://www.netflix.com/rs/". */
export function siteHost(website: string): string {
	try {
		return new URL(website).hostname.replace(/^www\./, '');
	} catch {
		return website;
	}
}
