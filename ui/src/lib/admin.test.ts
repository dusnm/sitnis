import { describe, expect, it } from 'vitest';
import { ago, bytes, hitRate, logParams, mailKind, pushService, release, uptime, cacheKind, addSample, chartPath, chartTop, used, auditParams, auditAction, auditName, auditReason, backupHealth, backupProblem, backupTag, type BackupRepository } from './admin';

describe('admin', () => {
	it('tells how the backups are', () => {
		const now = Date.parse('2026-12-25T12:00:00Z');
		const repo = (r: Partial<BackupRepository>): BackupRepository => ({
			name: 'local', readable: true, stored_bytes: 0, total_bytes: 0, archives: [{ name: 'daily-x', start: '2026-12-25T02:30:00Z', tag: 'daily' }], ...r
		});
		expect(backupHealth(repo({}), now)).toEqual({ text: 'u redu', kind: 'good' });
		expect(backupHealth(repo({ outcome: 'failed' }), now).kind).toBe('bad');
		expect(backupHealth(repo({ readable: false, archives: [] }), now).text).toBe('nedostupna');
		expect(backupHealth(repo({ archives: [] }), now).text).toBe('još nema kopija');
		// The daily one missed: the newest is two days old.
		expect(backupHealth(repo({ archives: [{ name: 'daily-y', start: '2026-12-23T02:30:00Z', tag: 'daily' }] }), now).text).toBe('zastarela');
	});

	it('says what is wrong with the backups', () => {
		expect(backupProblem({ repository: 'offsite', problem: 'failed' })).toBe('Poslednja rezervna kopija van servera nije uspela');
		expect(backupProblem({ repository: 'local', problem: 'stale' })).toBe('Nijedna rezervna kopija na ovom serveru u poslednjih 36 sati');
	});

	it('names backups by why they were made', () => {
		expect(backupTag('daily')).toBe('dnevna');
		expect(backupTag('pre-upgrade-1.10.0')).toBe('pre nadogradnje na 1.10.0');
		expect(backupTag('by-hand')).toBe('by-hand');
	});

	it('formats sizes', () => {
		expect(bytes(0)).toBe('0 B');
		expect(bytes(1536)).toBe('1,5 KB');
		expect(bytes(10 * 1024 * 1024)).toBe('10 MB');
		expect(bytes(250 * 1024 * 1024)).toBe('250 MB');
	});

	it('gives the cache hit rate', () => {
		expect(hitRate({ hits: 0, misses: 0 })).toBe('—');
		expect(hitRate({ hits: 87, misses: 13 })).toBe('87%');
	});

	it('says how long ago', () => {
		const now = Date.parse('2026-12-24T12:00:00Z');
		expect(ago('2026-12-24T11:59:30Z', now)).toBe('upravo');
		expect(ago('2026-12-24T11:55:00Z', now)).toBe('pre 5 minuta');
		expect(ago('2026-12-24T09:00:00Z', now)).toBe('pre 3 sata');
		expect(ago('2026-12-23T12:00:00Z', now)).toBe('pre 1 dan');
	});

	it('builds the log query', () => {
		expect(logParams({ level: 'WARN', q: '  ', requests: false })).toBe('level=WARN');
		expect(logParams({ level: 'INFO', q: 'smtp', requests: true, before: '2026-12-24T10:00:00.5Z' })).toBe(
			'level=INFO&q=smtp&requests=true&before=2026-12-24T10%3A00%3A00.5Z'
		);
	});

	it('names mail kinds and push services', () => {
		expect(mailKind('verify')).toBe('Potvrda adrese');
		expect(mailKind('new_kind')).toBe('new_kind');
		expect(pushService('fcm.googleapis.com')).toBe('Google (Chrome, Android)');
		expect(pushService('web.push.apple.com')).toBe('Apple (Safari, iPhone)');
		expect(pushService('push.example')).toBe('push.example');
	});

	it('says how long a server has run', () => {
		const now = Date.parse('2026-12-24T12:00:00Z');
		expect(uptime('2026-12-24T11:59:30Z', now)).toBe('manje od minuta');
		expect(uptime('2026-12-24T09:00:00Z', now)).toBe('3 sata');
		expect(uptime('2026-12-20T12:00:00Z', now)).toBe('4 dana');
	});

	it('names releases and cache kinds', () => {
		expect(release('v1.9.0')).toBe('1.9.0');
		expect(release('dev')).toBe('razvojna verzija');
		expect(release('')).toBe('razvojna verzija');
		expect(cacheKind('category-groups')).toBe('Grupe kategorija');
		expect(cacheKind('new-kind')).toBe('new-kind');
	});

	it('keeps the latest readings', () => {
		let l: number[] = [];
		for (let i = 1; i <= 5; i++) l = addSample(l, i, 3);
		expect(l).toEqual([3, 4, 5]);
	});

	it('draws the memory chart from the right edge', () => {
		// Two readings of five slots on a 100 × 50 chart: the newest at x=100.
		const p = chartPath([50, 100], 100, 50, 100, 5);
		expect(p.line).toBe('M75.0,25.0 L100.0,0.0');
		expect(p.area).toBe('M75.0,25.0 L100.0,0.0 L100,50 L75.0,50 Z');
		expect(chartPath([], 100, 50, 100, 5).line).toBe('');
		// Above the top it stays on the chart.
		expect(chartPath([200], 100, 50, 100, 5).line).toBe('M100.0,0.0');
		expect(chartTop([10, 20])).toBeCloseTo(23);
	});

	it('follows resident memory, or the runtime where there is none', () => {
		const m = { at: '', heap_bytes: 1, runtime_bytes: 5, rss_bytes: 9, limit_bytes: 0, goroutines: 1, gc_runs: 0 };
		expect(used(m)).toBe(9);
		expect(used({ ...m, rss_bytes: 0 })).toBe(5);
	});
});

describe('audit', () => {
	it('sends only the filters that are set', () => {
		expect(auditParams({ outcome: '', action: '', tokens: false, q: '  ' })).toBe('');
		expect(
			auditParams({ outcome: 'denied', action: 'admin', actor: 'u1', tokens: true, q: ' ip ', before: '2026-12-24T17:00:00Z' })
		).toBe('outcome=denied&action=admin&actor=u1&tokens=true&q=ip&before=2026-12-24T17%3A00%3A00Z');
	});

	it('names actions and users', () => {
		expect(auditAction('auth.login')).toBe('Prijava');
		expect(auditAction('something.new')).toBe('something.new');
		expect(auditName({ id: 'x', name: 'Ana', email: 'a@example.org' })).toBe('Ana');
		expect(auditName({ id: 'x', email: 'a@example.org' })).toBe('a@example.org');
		expect(auditName({ id: '01900000-0000-7000-8000-000000000009' })).toBe('obrisan nalog 000009');
	});

	it('words why an event failed', () => {
		expect(auditReason({ action: 'auth.login', status: 401 })).toBe('pogrešna adresa, lozinka ili kod');
		expect(auditReason({ action: 'admin.users', status: 401, reason: 'authentication required' })).toBe('authentication required');
		expect(auditReason({ action: 'auth.login', status: 429 })).toBe('previše pokušaja');
		expect(auditReason({ action: 'auth.logout', status: 200 })).toBe('');
	});
});
