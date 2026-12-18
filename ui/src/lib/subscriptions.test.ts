import { describe, expect, it } from 'vitest';
import {
	chargesThisMonth,
	dayText,
	groupBySite,
	groupLine,
	groupTitle,
	monthEnd,
	monthlyEquivalent,
	periodLabel,
	siteHost,
	siteKey,
	subscriptionLine,
	subscriptionSums
} from './subscriptions';
import type { Subscription } from './types';

const sub = (s: Partial<Subscription>): Subscription => ({
	id: 's1',
	owner_id: 'u1',
	name: 'Netflix',
	amount: 119900,
	currency: 'RSD',
	period: 'monthly',
	next_due_on: '2026-12-20',
	monthly_amount: 119900,
	created_at: '2026-12-01T10:00:00Z',
	...s
});

describe('periodLabel', () => {
	it('names every period, with the right form of "mesec"', () => {
		expect(periodLabel('weekly')).toBe('nedeljno');
		expect(periodLabel('monthly')).toBe('mesečno');
		expect(periodLabel('yearly')).toBe('godišnje');
		expect(periodLabel('months', 3)).toBe('na 3 meseca');
		expect(periodLabel('months', 6)).toBe('na 6 meseci');
		expect(periodLabel('months', 12)).toBe('na 12 meseci');
		expect(periodLabel('months', 21)).toBe('na 21 mesec');
		expect(periodLabel('months', 22)).toBe('na 22 meseca');
	});
});

describe('monthlyEquivalent', () => {
	it('rounds half up like the server', () => {
		expect(monthlyEquivalent(119900, 'monthly')).toBe(119900);
		expect(monthlyEquivalent(1200000, 'yearly')).toBe(100000);
		expect(monthlyEquivalent(100, 'months', 3)).toBe(33);
		expect(monthlyEquivalent(101, 'months', 2)).toBe(51);
		// 1.000 a week: 52 weeks in 12 months.
		expect(monthlyEquivalent(100000, 'weekly')).toBe(433333);
	});
});

describe('dates', () => {
	it('says today and tomorrow in words', () => {
		expect(dayText('2026-12-16', '2026-12-16')).toBe('danas');
		expect(dayText('2027-01-01', '2026-12-31')).toBe('sutra');
		expect(dayText('2027-01-15', '2026-12-16')).toBe('15. 1. 2027.');
	});

	it('finds the month’s end', () => {
		expect(monthEnd('2026-12-16')).toBe('2026-12-31');
		expect(monthEnd('2028-02-03')).toBe('2028-02-29');
	});

	it('writes a list line', () => {
		expect(subscriptionLine(sub({}), '2026-12-16')).toBe('mesečno · sledeća naplata 20. 12. 2026.');
		expect(subscriptionLine(sub({ cancelled_at: '2026-12-10T10:00:00Z' }), '2026-12-16')).toBe('mesečno · otkazana');
	});
});

describe('this month', () => {
	it('counts the charges left this month', () => {
		expect(chargesThisMonth(sub({}), '2026-12-16')).toBe(1);
		expect(chargesThisMonth(sub({ next_due_on: '2027-01-05' }), '2026-12-16')).toBe(0);
		// 17, 24 and 31 December.
		expect(chargesThisMonth(sub({ period: 'weekly', next_due_on: '2026-12-17' }), '2026-12-16')).toBe(3);
		expect(chargesThisMonth(sub({ cancelled_at: '2026-12-10T10:00:00Z' }), '2026-12-16')).toBe(0);
	});

	it('sums by currency, cancelled ones left out', () => {
		const list = [
			sub({}),
			sub({ id: 's2', amount: 1200, currency: 'EUR', period: 'yearly', next_due_on: '2027-03-01', monthly_amount: 100 }),
			sub({ id: 's3', cancelled_at: '2026-12-01T10:00:00Z' }),
			sub({ id: 's4', amount: 50000, period: 'weekly', next_due_on: '2026-12-24', monthly_amount: 216667 })
		];
		expect(subscriptionSums(list, '2026-12-16')).toEqual([
			{ currency: 'RSD', thisMonth: 119900 + 2 * 50000, monthly: 119900 + 216667 },
			{ currency: 'EUR', thisMonth: 0, monthly: 100 }
		]);
	});
});

describe('siteHost', () => {
	it('shows the host without www', () => {
		expect(siteHost('https://www.netflix.com/rs/')).toBe('netflix.com');
		expect(siteHost('nonsense')).toBe('nonsense');
	});
});

describe('siteKey', () => {
	it('drops the scheme, www, port, path and case', () => {
		for (const w of ['https://www.netflix.com/rs/', 'https://netflix.com', 'http://WWW.Netflix.com:8080/x?y=1', 'https://netflix.com./'])
			expect(siteKey(w)).toBe('netflix.com');
	});

	it('keeps a subdomain apart from its domain', () => {
		expect(siteKey('https://music.youtube.com/')).toBe('music.youtube.com');
		expect(siteKey('https://www.music.youtube.com/')).toBe('music.youtube.com');
		expect(siteKey('https://youtube.com/')).toBe('youtube.com');
	});

	it('reads multi-part and private suffixes', () => {
		expect(siteKey('https://www.bbc.co.uk')).toBe('bbc.co.uk');
		expect(siteKey('https://www.mojsajt.co.rs')).toBe('mojsajt.co.rs');
		expect(siteKey('https://alice.github.io')).toBe('alice.github.io');
		expect(siteKey('https://bob.github.io')).toBe('bob.github.io');
	});

	it('takes www off only as a subdomain', () => {
		// "www.github.io" is a site under the private suffix github.io.
		expect(siteKey('https://www.github.io')).toBe('www.github.io');
	});

	it('keeps the whole hostname of an IP or an unplaceable host', () => {
		expect(siteKey('http://192.168.1.10:8080/')).toBe('192.168.1.10');
		expect(siteKey('http://localhost:3000/')).toBe('localhost');
	});

	it('has none without a website', () => {
		expect(siteKey(undefined)).toBeNull();
		expect(siteKey('')).toBeNull();
		expect(siteKey('not a url')).toBeNull();
	});
});

describe('groupBySite', () => {
	const today = '2026-12-18';

	it('groups two or more for one site, at the place of the first', () => {
		const list = [
			sub({ id: 'a', name: 'Spotify', website: 'https://spotify.com', next_due_on: '2026-12-19' }),
			sub({ id: 'b', name: 'Google One', website: 'https://one.google.com', next_due_on: '2026-12-20' }),
			sub({ id: 'c', name: 'Spotify', website: 'https://www.spotify.com/rs/', next_due_on: '2026-12-22' }),
			sub({ id: 'd', name: 'Teretana', next_due_on: '2026-12-23' }),
			sub({ id: 'e', name: 'YouTube Music', website: 'https://music.youtube.com', next_due_on: '2026-12-24' }),
			sub({ id: 'f', name: 'YouTube', website: 'https://youtube.com', next_due_on: '2026-12-25' })
		];
		const out = groupBySite(list);
		expect(out.map((e) => ('group' in e ? e.group.key : e.sub.id))).toEqual(['spotify.com', 'b', 'd', 'e', 'f']);

		const first = out[0];
		if (!first || !('group' in first)) throw new Error('not grouped');
		const g = first.group;
		expect(g.members.map((m) => m.id)).toEqual(['a', 'c']);
		expect(g.title).toBe('Spotify');
		expect(g.next_due_on).toBe('2026-12-19');
		expect(groupLine(g, today)).toBe('2 pretplate · sledeća naplata sutra');
	});

	it('titles by the names\' common words, else the site, and sums a month by currency', () => {
		const [e] = groupBySite([
			sub({ id: 'a', name: 'Netflix Basic', website: 'https://netflix.com', monthly_amount: 100000 }),
			sub({ id: 'b', name: 'Netflix Premium', website: 'https://www.netflix.com', monthly_amount: 200000 }),
			sub({ id: 'c', name: 'Netflix', website: 'https://netflix.com/us', currency: 'EUR', monthly_amount: 1500 })
		]);
		if (!e || !('group' in e)) throw new Error('not grouped');
		expect(e.group.title).toBe('Netflix');
		expect(e.group.monthly).toEqual([
			{ currency: 'RSD', amount: 300000 },
			{ currency: 'EUR', amount: 1500 }
		]);
	});

	it('says cancelled ones are cancelled', () => {
		const [e] = groupBySite([
			sub({ id: 'a', website: 'https://netflix.com', cancelled_at: '2026-12-01T00:00:00Z' }),
			sub({ id: 'b', website: 'https://netflix.com', cancelled_at: '2026-11-01T00:00:00Z' })
		]);
		if (!e || !('group' in e)) throw new Error('not grouped');
		expect(groupLine(e.group, today)).toBe('2 pretplate · otkazane');
	});
});

describe('groupTitle', () => {
	it('takes the words the names start with', () => {
		expect(groupTitle(['Netflix', 'Netflix (za mamu)'])).toBe('Netflix');
		expect(groupTitle(['Netflix Basic', 'netflix premium'])).toBe('Netflix');
		expect(groupTitle(['YouTube Premium', 'YouTube Music'])).toBe('YouTube');
		expect(groupTitle(['Amazon Prime Video', 'Amazon Prime Music'])).toBe('Amazon Prime');
		expect(groupTitle(['Spotify', ' spotify '])).toBe('Spotify');
	});

	it('compares whole words only', () => {
		expect(groupTitle(['Netflix', 'Netflixy'])).toBe('');
	});

	it('stops before brackets and separators', () => {
		expect(groupTitle(['Netflix (za mamu)', 'Netflix (za tatu)'])).toBe('Netflix');
		expect(groupTitle(['HBO Max – osnovni', 'HBO Max – premium'])).toBe('HBO Max');
		expect(groupTitle(['Disney+: porodica', 'Disney+: ja'])).toBe('Disney+');
		expect(groupTitle(['Sky: Sport', 'Sky: Filmovi'])).toBe('Sky');
	});

	it('has none when they share no word', () => {
		expect(groupTitle(['Google One', 'Gmail'])).toBe('');
	});
});
