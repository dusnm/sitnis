import { describe, expect, it } from 'vitest';

import {
	describePrice as describe0,
	hasPrice,
	move,
	opensSearch,
	searchable,
	suggestions,
	words,
	type SearchResults
} from './search';

const empty: SearchResults = { merchants: [], items: [], categories: [], groups: [] };

describe('searchable', () => {
	it('needs two letters, trimmed', () => {
		expect(searchable(' a ')).toBe('');
		expect(searchable(' ma ')).toBe('ma');
		expect(searchable('čž')).toBe('čž');
	});
});

describe('suggestions', () => {
	it('lists nothing while too short, waiting, or nothing found', () => {
		expect(suggestions('m', { ...empty, merchants: [{ name: 'MAXI', count: 1, last_at: '2026-12-10T10:00:00Z' }] })).toEqual([]);
		expect(suggestions('maxi', null)).toEqual([]);
		expect(suggestions('maxi', empty)).toEqual([]);
	});

	it('starts with whole lists, then merchants, items and categories', () => {
		const got = suggestions(' mleko ', {
			merchants: [{ name: 'MAXI DOO', count: 12, last_at: '2026-12-10T10:00:00Z' }],
			items: [{ name: 'MLEKO 2,8% 1L', count: 1, last_at: '2026-12-02T10:00:00Z' }],
			categories: [{ id: 'c1', name: 'Mleko i mlečni', group_id: 'g1', group_name: 'Namirnice' }],
			groups: [{ id: 'g2', name: 'Mlečno' }]
		});

		expect(got.map((s) => [s.kind, s.section, s.href])).toEqual([
			['merchants', '', '/expenses?merchant=mleko'],
			['all', '', '/items?q=mleko'],
			['merchant', 'Prodavci', '/expenses?merchant=MAXI+DOO'],
			['item', 'Stavke', '/items?q=MLEKO+2%2C8%25+1L'],
			['group', 'Kategorije', '/items?category=group%3Ag2'],
			['category', 'Kategorije', '/items?category=c1']
		]);
		expect(got[0].label).toBe('Svi računi prodavaca sa „mleko“');
		expect(got[1].label).toBe('Sve stavke sa „mleko“');
		expect(got[2].detail).toBe('12 računa · poslednji 10. decembar 2026.');
		expect(got[3].detail).toBe('1 put · poslednji 2. decembar 2026.');
		expect(got[5].detail).toBe('Namirnice');
	});

	it('opens the likelier list first', () => {
		const name = (n: string, count: number) => ({ name: n, count, last_at: '2026-12-10T10:00:00Z' });
		const r = { merchants: [], items: [], categories: [], groups: [] };
		const first = (q: string, x: Partial<SearchResults>) => suggestions(q, { ...r, ...x }).map((s) => s.kind);

		// A seller only: its receipts, so Enter doesn't search items for it.
		expect(first('maxi', { merchants: [name('MAXI DOO', 3)] })).toEqual(['merchants', 'all', 'merchant']);
		// Items bought more often than from the seller: items first.
		expect(first('kafa', { merchants: [name('KAFETERIJA', 1)], items: [name('Kafa', 9)] })).toEqual([
			'all',
			'merchants',
			'merchant',
			'item'
		]);
		// No seller: no seller row.
		expect(first('mleko', { items: [name('Mleko', 2)] })).toEqual(['all', 'item']);
	});
});

describe('move', () => {
	it('wraps around the ends', () => {
		expect(move(-1, 1, 3)).toBe(0);
		expect(move(2, 1, 3)).toBe(0);
		expect(move(0, -1, 3)).toBe(2);
		expect(move(-1, -1, 3)).toBe(1);
		expect(move(0, 1, 0)).toBe(-1);
	});
});

describe('opensSearch', () => {
	const key = (key: string, mods: Partial<{ ctrlKey: boolean; metaKey: boolean; altKey: boolean }> = {}) => ({
		key,
		ctrlKey: false,
		metaKey: false,
		altKey: false,
		...mods
	});

	it('opens on Ctrl+K or ⌘K, even while typing', () => {
		expect(opensSearch(key('k', { ctrlKey: true }), true)).toBe(true);
		expect(opensSearch(key('K', { metaKey: true }), false)).toBe(true);
		expect(opensSearch(key('k', { ctrlKey: true, altKey: true }), false)).toBe(false);
	});

	it('opens on / only outside a field', () => {
		expect(opensSearch(key('/'), false)).toBe(true);
		expect(opensSearch(key('/'), true)).toBe(false);
		expect(opensSearch(key('k'), false)).toBe(false);
	});
});

describe('amounts', () => {
	it('tells an amount from words', () => {
		for (const q of ['>3000', '> 3.000', '>=3000', '≤12,5', '=3000', '~3000', '1000-3000', '1.000 – 3.000', 'maxi <500']) {
			expect(hasPrice(q), q).toBe(true);
		}
		for (const q of ['maxi', 'kifla 3000', 'mleko 2,8%', '2026-12-01', '7-eleven']) {
			expect(hasPrice(q), q).toBe(false);
		}
	});

	it('searches for an amount alone, even one letter long', () => {
		expect(searchable('>3')).toBe('>3');
		expect(searchable('=5')).toBe('=5');
	});

	it('leaves the words', () => {
		expect(words('maxi > 3.000')).toBe('maxi');
		expect(words('1.000 – 3.000 čokolada milka')).toBe('čokolada milka');
		expect(words('~3000')).toBe('');
		expect(words('kifla 3000')).toBe('kifla 3000');
	});

	it('says how the amount was read', () => {
		const p = { currency: 'RSD' };
		const describePrice = (x: Parameters<typeof describe0>[0]) => describe0(x).replace(/\s/g, ' ');
		expect(describePrice({ ...p, min: 300000, min_exclusive: true })).toBe('preko 3.000,00 RSD');
		expect(describePrice({ ...p, max: 300000 })).toBe('do 3.000,00 RSD');
		expect(describePrice({ ...p, min: 300000, max: 300000, exact: true })).toBe('tačno 3.000,00 RSD');
		expect(describePrice({ ...p, min: 270000, max: 330000 })).toBe('od 2.700,00 RSD do 3.300,00 RSD');
		expect(describePrice({ ...p, min: 100000, max: 300000, min_exclusive: true, max_exclusive: true })).toBe(
			'preko 1.000,00 RSD, ispod 3.000,00 RSD'
		);
	});

	it('lists receipts and filters every link by the amount, in dinars', () => {
		const r: SearchResults = {
			merchants: [{ name: 'MAXI DOO', count: 2, last_at: '2026-12-10T10:00:00Z' }],
			items: [{ name: 'Kafa', count: 1, last_at: '2026-12-10T10:00:00Z' }],
			categories: [],
			groups: [],
			expenses: [{ id: 'e1', merchant: 'MAXI DOO', issued_at: '2026-12-10T10:00:00Z', total: 350000, currency: 'RSD' }],
			price: { currency: 'EUR', min: 3000, min_exclusive: true, min_total: 351601 }
		};

		const s = suggestions('>30', r);
		expect(s.map((x) => [x.kind, x.href])).toEqual([
			['all', '/expenses?min=3516%2C01'],
			['expense', '/expenses/e1'],
			['merchant', '/expenses?merchant=MAXI+DOO&min=3516%2C01'],
			['item', '/items?q=Kafa&min=3516%2C01']
		]);
		expect(s[0].label).toBe('Svi računi');
		expect(s[0].detail).toMatch(/^preko 30,00/);
		expect(s[1].section).toBe('Računi');

		const w = suggestions('kafa <100', { ...r, price: { currency: 'RSD', max: 10000, max_exclusive: true, max_total: 9999 } });
		expect(w.find((x) => x.kind === 'all')).toMatchObject({ label: 'Sve stavke sa „kafa“', href: '/items?q=kafa&max=99%2C99' });
		expect(w.find((x) => x.kind === 'merchants')).toMatchObject({ href: '/expenses?merchant=kafa&max=99%2C99' });
	});
});
