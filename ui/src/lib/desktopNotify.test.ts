import { describe, expect, it } from 'vitest';
import { newSince, noticeFor, noticesFor } from './desktopNotify.svelte';
import type { Notification } from './types';

const note = (over: Partial<Notification>): Notification => ({
	id: 'n1',
	kind: 'data_export',
	created_at: '2026-12-15T10:00:00Z',
	...over
});

describe('desktop notifications', () => {
	it('say what the push would', () => {
		const expense = { id: 'e1', merchant: 'Maxi', total: 123450, currency: 'RSD', portion: 61725 };
		const actor = { id: 'u2', display_name: 'Ana' };

		expect(noticeFor(note({ kind: 'expense_assigned', expense, actor }))).toEqual({
			title: 'Ana je dodao/la trošak za vas',
			body: expect.stringMatching(/^Maxi, 1\.234,50\sRSD$/),
			url: '/expenses/e1'
		});
		expect(noticeFor(note({ kind: 'expense_split', expense, actor }))).toMatchObject({
			title: 'Ana je raspodelio/la račun i na vas',
			body: expect.stringMatching(/^Maxi, vaš deo 617,25\sRSD$/),
			url: '/expenses/e1'
		});
		expect(
			noticeFor(note({ kind: 'cheque_due', expense, cheque: { n: 2, count: 6, due_on: '2026-12-16', amount: 20000 } }))
		).toMatchObject({ title: 'Sutra se može unovčiti ček', body: expect.stringMatching(/^Maxi: ček 2 od 6, 200,00\sRSD$/) });
		expect(noticeFor(note({ kind: 'app_updated', app_version: '1.4.0' }))).toEqual({
			title: 'Sitniš je ažuriran',
			body: 'Verzija 1.4.0 je spremna. Pogledajte šta je novo.',
			url: '/whats-new'
		});
		expect(noticeFor(note({ kind: 'data_export' }))).toMatchObject({ title: 'Vaši podaci su spremni', url: '/files#podaci' });
		// A former member, and a kind this version doesn't know.
		expect(noticeFor(note({ kind: 'expense_assigned', expense })).title).toBe('Član domaćinstva je dodao/la trošak za vas');
		expect(noticeFor(note({ kind: 'something_new' as Notification['kind'] }))).toEqual({
			title: 'Novo obaveštenje',
			url: '/inbox'
		});
	});

	it('pick the unread ones since the last check, oldest first', () => {
		const list = [
			note({ id: 'c', created_at: '2026-12-15T12:00:00Z' }),
			note({ id: 'b', created_at: '2026-12-15T11:00:00Z', read_at: '2026-12-15T11:30:00Z' }),
			note({ id: 'a', created_at: '2026-12-15T11:00:00Z' }),
			note({ id: 'old', created_at: '2026-12-14T09:00:00Z' })
		];
		const { fresh, latest } = newSince(list, '2026-12-15T10:00:00Z');
		expect(fresh.map((n) => n.id)).toEqual(['a', 'c']);
		expect(latest).toBe('2026-12-15T12:00:00Z');
		expect(newSince([], '2026-12-15T10:00:00Z')).toEqual({ fresh: [], latest: '2026-12-15T10:00:00Z' });
	});

	it('sum up many at once', () => {
		expect(noticesFor([note({}), note({})])).toHaveLength(2);
		expect(noticesFor([note({}), note({}), note({}), note({})])).toEqual([
			{ title: '4 nova obaveštenja', body: 'Pogledajte ih u Obaveštenjima.', url: '/inbox' }
		]);
		expect(noticesFor(Array.from({ length: 5 }, () => note({})))[0].title).toBe('5 novih obaveštenja');
		expect(noticesFor(Array.from({ length: 21 }, () => note({})))[0].title).toBe('21 novo obaveštenje');
	});
});
