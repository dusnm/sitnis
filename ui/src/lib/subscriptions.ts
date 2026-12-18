// Subscriptions (/subscriptions): recurring payments that become an
// expense every period until cancelled. The server charges them; this
// names their periods and previews what they cost, the way it does (see
// pkg/subscription).

import { parse } from 'tldts';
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

/**
 * Which site a subscription is for, to group those that share one:
 * the hostname with a leading "www" taken off its subdomain, so
 * "https://www.netflix.com/rs/" and "netflix.com" share "netflix.com"
 * while "music.youtube.com" keeps its own. The Public Suffix List
 * (tldts) tells the subdomain from the domain and its suffix ("co.uk",
 * "github.io"); an IP address or a host it can't place keeps its whole
 * hostname. null without a website.
 */
export function siteKey(website?: string): string | null {
	if (!website) return null;

	let host: string;
	try {
		host = new URL(website).hostname.toLowerCase().replace(/\.$/, '');
	} catch {
		return null;
	}
	if (!host) return null;

	const p = parse(host, { allowPrivateDomains: true });
	if (p.isIp || !p.domain) return host;

	const sub = (p.subdomain ?? '').split('.').filter(Boolean);
	if (sub[0] === 'www') sub.shift();

	return [...sub, p.domain].join('.');
}

/** Two or more subscriptions for one site, listed as one row. */
export interface SubscriptionGroup {
	key: string;
	/** The words their names start with, else the site (groupTitle). */
	title: string;
	members: Subscription[];
	/** The earliest next charge among them. */
	next_due_on: string;
	/** What they cost a month, by currency, the largest first. */
	monthly: { currency: string; amount: number }[];
}

export type SubscriptionEntry = { sub: Subscription } | { group: SubscriptionGroup };

/**
 * The list with subscriptions for the same site (siteKey) gathered into
 * one group, at the place of the first of them, so the server's order
 * (next charge first) holds. A site with one subscription, or one
 * without a website, stays a plain entry.
 */
export function groupBySite(list: Subscription[]): SubscriptionEntry[] {
	const bySite = new Map<string, Subscription[]>();
	for (const s of list) {
		const key = siteKey(s.website);
		if (!key) continue;
		const members = bySite.get(key);
		if (members) members.push(s);
		else bySite.set(key, [s]);
	}

	const out: SubscriptionEntry[] = [];
	const placed = new Set<string>();
	for (const s of list) {
		const key = siteKey(s.website);
		const members = key ? bySite.get(key)! : [];
		if (!key || members.length < 2) {
			out.push({ sub: s });
			continue;
		}
		if (placed.has(key)) continue;
		placed.add(key);
		out.push({ group: makeGroup(key, members) });
	}

	return out;
}

function makeGroup(key: string, members: Subscription[]): SubscriptionGroup {
	const sums = new Map<string, number>();
	for (const m of members) sums.set(m.currency, (sums.get(m.currency) ?? 0) + m.monthly_amount);

	return {
		key,
		title: groupTitle(members.map((m) => m.name)) || key,
		members,
		next_due_on: members.reduce((min, m) => (m.next_due_on < min ? m.next_due_on : min), members[0]!.next_due_on),
		monthly: [...sums].map(([currency, amount]) => ({ currency, amount })).sort((a, b) => b.amount - a.amount)
	};
}

/**
 * The whole words the names start with, as the first has them, case not
 * minding: "Netflix" for "Netflix" and "Netflix (za mamu)", "YouTube" for
 * "YouTube Premium" and "YouTube Music". It stops before a word opening a
 * bracket or a separator ("(za", "–") and drops punctuation left at its
 * end; "" when they share no word.
 */
export function groupTitle(names: string[]): string {
	const words = names.map((n) => n.trim().split(/\s+/).filter(Boolean));
	const fold = (w: string) => w.toLocaleLowerCase('sr');
	const first = words[0] ?? [];

	let n = 0;
	while (n < first.length && words.every((w) => w[n] !== undefined && fold(w[n]!) === fold(first[n]!))) {
		if (/^[([{\-–—|·:/]/.test(first[n]!)) break;
		n++;
	}

	return first
		.slice(0, n)
		.join(' ')
		.replace(/[\s\-–—|·:,;/([{]+$/, '');
}

/** "3 pretplate · sledeća naplata 15. 1. 2027.", or "3 pretplate · otkazane" for cancelled ones. */
export function groupLine(g: SubscriptionGroup, today: string): string {
	const n = count(g.members.length, 'pretplata', 'pretplate', 'pretplata');
	if (g.members.every((m) => m.cancelled_at)) return `${n} · otkazane`;

	return `${n} · sledeća naplata ${dayText(g.next_due_on, today)}`;
}
