// The admin page's API (/api/v1/admin/...), for administrators only, and
// how its figures read in Serbian. Administrators see accounts and
// counts, never a household's expenses.

import { get, post } from './api';
import { count } from './format';

export interface AdminFeatures {
	email: boolean;
	push: boolean;
	price_refresh: boolean;
	monthly_reports: boolean;
	cache: boolean;
	log_file: boolean;
}

export interface AdminCounts {
	users: number;
	verified_users: number;
	admins: number;
	households: number;
	active_sessions: number;
	push_subscriptions: number;
	expenses: number;
	database_bytes: number;
	report_files: number;
	report_bytes: number;
	export_files: number;
	export_bytes: number;
	photos: number;
	mail_queued: number;
	mail_failed: number;
	/** Sent in the last 30 days. */
	mail_sent: number;
	/** Data exports pending for over an hour. */
	exports_stuck: number;
	exports_failed: number;
}

export interface CacheStats {
	kind: string;
	entries: number;
	hits: number;
	misses: number;
}

export interface Overview {
	/** Empty for a development build. */
	version: string;
	started_at: string;
	schema: string;
	schema_at?: string;
	features: AdminFeatures;
	counts: AdminCounts;
	cache: CacheStats[];
	failed_jobs: string[];
	/** Backup repositories in trouble. */
	backup_problems: { repository: 'local' | 'offsite'; problem: 'unreadable' | 'failed' | 'none' | 'stale' }[];
}

export interface AdminUser {
	id: string;
	email: string;
	display_name: string;
	created_at: string;
	email_verified: boolean;
	totp: boolean;
	admin: boolean;
	household_id?: string;
	household_members: number;
	sessions: number;
	last_active_at?: string;
	push_devices: number;
}

export interface AdminHousehold {
	id: string;
	created_at: string;
	members: string[];
	expenses: number;
	subscriptions: number;
}

export interface AdminInvite {
	id: string;
	status: 'unused' | 'used' | 'revoked';
	/** Empty: made on the server (sitnis invite). */
	created_by: string;
	created_at: string;
	used_by?: string;
	used_at?: string;
	revoked_at?: string;
}

export interface AdminMail {
	id: string;
	kind: string;
	to: string;
	attempts: number;
	next_attempt_at?: string;
	failed_at?: string;
	last_error?: string;
	created_at: string;
	retryable: boolean;
}

export interface MailList {
	mail: AdminMail[];
	limit: number;
	/** Whether the server sends mail. */
	email: boolean;
}

export interface Push {
	services: { host: string; count: number }[];
	enabled: boolean;
}

export type JobName =
	| 'rates'
	| 'prices'
	| 'monthly_reports'
	| 'subscription_charges'
	| 'cheque_reminders'
	| 'data_exports'
	| 'receipts'
	| 'subscription_icons'
	| 'email'
	| 'session_purge';

export interface Job {
	name: JobName;
	enabled: boolean;
	/** Whether the server records its runs; the others are queues. */
	tracked: boolean;
	runnable: boolean;
	running: boolean;
	last_start?: string;
	last_finish?: string;
	last_error?: string;
	runs: number;
	failures: number;
}

export interface PriceSource {
	source: string;
	checked_at: string;
	imported_at?: string;
	last_error?: string;
}

export interface JobFacts {
	rates_date?: string;
	rates_fetched_at?: string;
	prices_started_at?: string;
	prices_finished_at?: string;
	prices_checked: number;
	prices_imported: number;
	prices_failed: number;
	prices_categorized: number;
	price_sources: PriceSource[];
	reports_month?: string;
	reports_made: number;
	exports_pending: number;
	exports_failed: number;
	export_error?: string;
	receipts_pending: number;
	icons_pending: number;
}

export interface Jobs {
	jobs: Job[];
	facts: JobFacts;
}

export interface LogRecord {
	time: string;
	level: string;
	message: string;
	attrs: Record<string, unknown>;
}

export interface Logs {
	/** False when the server doesn't keep its log file (APP_LOG_DIR). */
	enabled: boolean;
	records: LogRecord[];
	before?: string;
	more: boolean;
}

export interface LogQuery {
	level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR';
	q: string;
	requests: boolean;
	before?: string;
}

export const loadOverview = () => get<Overview>('/admin/overview').then((r) => r.data);
export const loadUsers = (q = '') =>
	get<{ users: AdminUser[]; limit: number }>(`/admin/users${q ? `?q=${encodeURIComponent(q)}` : ''}`).then((r) => r.data);
export const loadHouseholds = () => get<{ households: AdminHousehold[] }>('/admin/households').then((r) => r.data.households);
export const signOutUser = (id: string) => post<{ sessions: number }>(`/admin/users/${id}/sign-out`).then((r) => r.data.sessions);
export const loadInvites = () => get<{ invites: AdminInvite[]; limit: number }>('/admin/invites').then((r) => r.data);
export const loadMail = (status: 'queued' | 'failed') => get<MailList>(`/admin/email?status=${status}`).then((r) => r.data);
export const retryMail = (id: string) => post<void>(`/admin/email/${id}/retry`);
export const retryAllMail = () => post<{ queued: number }>('/admin/email/retry').then((r) => r.data.queued);
export const loadPush = () => get<Push>('/admin/push').then((r) => r.data);
export const loadJobs = () => get<Jobs>('/admin/jobs').then((r) => r.data);
export const runJob = (name: JobName) => post<void>(`/admin/jobs/${name}/run`);

export interface BackupArchive {
	name: string;
	start: string;
	/** daily, pre-upgrade-X.Y.Z, or another tag. */
	tag: string;
}

export interface BackupRepository {
	name: 'local' | 'offsite';
	outcome?: 'ok' | 'failed';
	readable: boolean;
	stored_bytes: number;
	total_bytes: number;
	latest?: {
		name: string;
		start: string;
		end?: string;
		duration_seconds: number;
		original_bytes: number;
		compressed_bytes: number;
		added_bytes: number;
		files: number;
	};
	/** Newest first. */
	archives: BackupArchive[];
}

export interface Backups {
	available: boolean;
	written_at?: string;
	keep_within?: string;
	repositories: BackupRepository[];
}

export const loadBackups = () => get<Backups>('/admin/backups').then((r) => r.data);

/** A backup more than this old means the daily one didn't happen. */
export const BACKUP_STALE_HOURS = 36;

/** How a repository's backups are: what to say and whether it's trouble. */
export function backupHealth(r: BackupRepository, now = Date.now()): { text: string; kind: 'good' | 'bad' } {
	if (!r.readable) return { text: 'nedostupna', kind: 'bad' };
	if (r.outcome === 'failed') return { text: 'poslednja nije uspela', kind: 'bad' };
	const newest = r.archives[0];
	if (!newest) return { text: 'još nema kopija', kind: 'bad' };
	if (now - new Date(newest.start).getTime() > BACKUP_STALE_HOURS * 3600_000) return { text: 'zastarela', kind: 'bad' };

	return { text: 'u redu', kind: 'good' };
}

/** A backup problem from the overview, in a sentence. */
export function backupProblem(p: Overview['backup_problems'][number]): string {
	const where = p.repository === 'local' ? 'na ovom serveru' : 'van servera';
	switch (p.problem) {
		case 'unreadable':
			return `Rezervne kopije ${where} ne mogu da se pročitaju`;
		case 'failed':
			return `Poslednja rezervna kopija ${where} nije uspela`;
		case 'none':
			return `Još nema rezervnih kopija ${where}`;
		default:
			return `Nijedna rezervna kopija ${where} u poslednjih ${BACKUP_STALE_HOURS} sati`;
	}
}

/** An archive's tag in Serbian. */
export function backupTag(tag: string): string {
	if (tag === 'daily') return 'dnevna';
	const up = /^pre-upgrade-(.+)$/.exec(tag);
	if (up) return `pre nadogradnje na ${up[1]}`;

	return tag;
}

/** The log's query string: level, text, request log, page. */
export function logParams(q: LogQuery): string {
	const p = new URLSearchParams({ level: q.level });
	if (q.q.trim()) p.set('q', q.q.trim());
	if (q.requests) p.set('requests', 'true');
	if (q.before) p.set('before', q.before);

	return p.toString();
}

export const loadLogs = (q: LogQuery) => get<Logs>(`/admin/logs?${logParams(q)}`).then((r) => r.data);

/** The jobs in Serbian: what each does and when. */
export const JOBS: Record<JobName, { label: string; when: string }> = {
	rates: { label: 'Kursna lista NBS', when: 'svaki dan u 08:05, do podneva ponovo ako ne uspe' },
	prices: { label: 'Cenovnici trgovaca', when: 'svaki dan u 04:00' },
	monthly_reports: { label: 'Mesečni izveštaji', when: '1. u mesecu' },
	subscription_charges: { label: 'Naplata pretplata', when: 'svaki dan u 06:00' },
	cheque_reminders: { label: 'Podsetnici za čekove', when: 'svaki dan u 09:00' },
	data_exports: { label: 'Kopije podataka', when: 'čim se zatraže' },
	receipts: { label: 'Preuzimanje računa sa portala', when: 'čim se račun skenira' },
	subscription_icons: { label: 'Ikonice pretplata', when: 'čim se doda sajt' },
	email: { label: 'Slanje pošte', when: 'stalno' },
	session_purge: { label: 'Brisanje isteklih sesija i stare pošte', when: 'svakog sata' }
};

/** The mail kinds in Serbian. */
const MAIL_KINDS: Record<string, string> = {
	verify: 'Potvrda adrese',
	reset: 'Nova lozinka',
	change_confirm: 'Potvrda nove adrese',
	change_notice: 'Obaveštenje o promeni adrese',
	password_changed: 'Promena lozinke',
	report: 'Mesečni izveštaj',
	security: 'Bezbednost',
	household: 'Domaćinstvo',
	account_deleted: 'Brisanje naloga',
	data_export: 'Kopija podataka'
};

export const mailKind = (kind: string) => MAIL_KINDS[kind] ?? kind;

/** A size in bytes, e.g. "1,5 MB". */
export function bytes(n: number): string {
	const units = ['B', 'KB', 'MB', 'GB', 'TB'];
	let i = 0;
	let v = n;
	while (v >= 1024 && i < units.length - 1) {
		v /= 1024;
		i++;
	}

	const digits = i === 0 || v >= 100 ? 0 : 1;

	return `${v.toLocaleString('sr-Latn-RS', { maximumFractionDigits: digits, minimumFractionDigits: 0 })} ${units[i]}`;
}

/** The share of hits, e.g. "87%"; "—" before any read. */
export function hitRate(c: Pick<CacheStats, 'hits' | 'misses'>): string {
	const all = c.hits + c.misses;
	if (all === 0) return '—';

	return `${Math.round((c.hits / all) * 100)}%`;
}

/** How long ago, roughly, e.g. "pre 5 minuta", "pre 3 dana". */
export function ago(iso: string, now = Date.now()): string {
	const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000));
	if (s < 60) return 'upravo';
	const m = Math.floor(s / 60);
	if (m < 60) return `pre ${count(m, 'minut', 'minuta', 'minuta')}`;
	const h = Math.floor(m / 60);
	if (h < 24) return `pre ${count(h, 'sat', 'sata', 'sati')}`;
	const d = Math.floor(h / 24);

	return `pre ${count(d, 'dan', 'dana', 'dana')}`;
}

/** A push service's host as its owner's name. */
export function pushService(host: string): string {
	if (host.endsWith('googleapis.com') || host.endsWith('google.com')) return 'Google (Chrome, Android)';
	if (host.endsWith('mozilla.com') || host.endsWith('mozaws.net')) return 'Mozilla (Firefox)';
	if (host.endsWith('push.apple.com')) return 'Apple (Safari, iPhone)';
	if (host.endsWith('notify.windows.com')) return 'Microsoft (Edge, Windows)';

	return host || 'nepoznat';
}

/** How long since, e.g. "3 sata", "manje od minuta": a server's uptime. */
export function uptime(iso: string, now = Date.now()): string {
	const a = ago(iso, now);

	return a === 'upravo' ? 'manje od minuta' : a.replace(/^pre /, '');
}

/** The cache's kinds (pkg/container/cache.go) in Serbian. */
const CACHE_KINDS: Record<string, string> = {
	report: 'Izveštaji (Statistika, Početna, budžet)',
	categories: 'Kategorije',
	'category-groups': 'Grupe kategorija',
	obligations: 'Obaveze'
};

export const cacheKind = (kind: string) => CACHE_KINDS[kind] ?? kind;

/** A release for people: "1.9.0", or "razvojna verzija" for a dev build. */
export const release = (version: string) => (!version || version === 'dev' ? 'razvojna verzija' : version.replace(/^v/, ''));

/** What the server's process uses now (GET /admin/memory). */
export interface Memory {
	at: string;
	heap_bytes: number;
	runtime_bytes: number;
	/** 0 when the system doesn't say. */
	rss_bytes: number;
	/** 0 when there is no limit. */
	limit_bytes: number;
	goroutines: number;
	gc_runs: number;
}

export const loadMemory = () => get<Memory>('/admin/memory').then((r) => r.data);

/** The memory the chart follows: resident, or the runtime's where the system doesn't say. */
export const used = (m: Memory) => m.rss_bytes || m.runtime_bytes;

/** Keeps the latest max readings, oldest first. */
export function addSample<T>(list: T[], s: T, max: number): T[] {
	const out = [...list, s];

	return out.length > max ? out.slice(out.length - max) : out;
}

/**
 * An SVG path through values on a width × height chart, scaled to top
 * (the highest value shown), the newest at the right edge and slots
 * readings apart; and the area under it, closed along the bottom.
 */
export function chartPath(values: number[], width: number, height: number, top: number, slots: number) {
	if (!values.length || top <= 0) return { line: '', area: '' };

	const step = width / Math.max(1, slots - 1);
	const x0 = width - (values.length - 1) * step;
	const y = (v: number) => height - Math.min(1, Math.max(0, v / top)) * height;
	const pts = values.map((v, i) => `${(x0 + i * step).toFixed(1)},${y(v).toFixed(1)}`);
	const line = `M${pts.join(' L')}`;

	return { line, area: `${line} L${width},${height} L${x0.toFixed(1)},${height} Z` };
}

/** A chart's top: a little above the highest reading, so the line doesn't touch the edge. */
export const chartTop = (values: number[]) => Math.max(...values, 1) * 1.15;

export interface AuditUser {
	id: string;
	/** Email and name are missing when the user has been deleted. */
	email?: string;
	name?: string;
}

export type Outcome = 'success' | 'denied' | 'failure';

export interface AuditEvent {
	time: string;
	action: string;
	outcome: Outcome;
	reason?: string;
	/** Who acted; missing when no one was signed in. */
	actor?: AuditUser;
	/** The user acted on (or, for a sign-in, who signed in). */
	user?: AuditUser;
	ip?: string;
	method?: string;
	path?: string;
	status?: number;
	request_id?: string;
	details?: Record<string, unknown>;
}

export interface Audit {
	/** False when the server doesn't keep the audit log file (APP_LOG_DIR). */
	enabled: boolean;
	events: AuditEvent[];
	before?: string;
	more: boolean;
}

export interface AuditQuery {
	outcome: Outcome | '';
	/** An action or its start, e.g. "auth" or "admin.users". */
	action: string;
	/** A user's ID: only what they did. */
	actor?: string;
	tokens: boolean;
	q: string;
	before?: string;
}

export function auditParams(q: AuditQuery): string {
	const p = new URLSearchParams();
	if (q.outcome) p.set('outcome', q.outcome);
	if (q.action) p.set('action', q.action);
	if (q.actor) p.set('actor', q.actor);
	if (q.tokens) p.set('tokens', 'true');
	if (q.q.trim()) p.set('q', q.q.trim());
	if (q.before) p.set('before', q.before);

	return p.toString();
}

export const loadAudit = (q: AuditQuery) => get<Audit>(`/admin/audit?${auditParams(q)}`).then((r) => r.data);

/** The audited actions in Serbian. */
const AUDIT_ACTIONS: Record<string, string> = {
	'auth.login': 'Prijava',
	'auth.login_totp': 'Prijava, kod iz aplikacije',
	'auth.logout': 'Odjava',
	'auth.register': 'Registracija',
	'auth.email_verify': 'Potvrda adrese',
	'auth.password_forgot': 'Zaboravljena lozinka',
	'auth.password_reset': 'Nova lozinka iz pošte',
	'auth.password_change': 'Promena lozinke',
	'auth.totp.setup': 'Početak podešavanja dvostepene prijave',
	'auth.totp.enable': 'Uključena dvostepena prijava',
	'auth.totp.disable': 'Isključena dvostepena prijava',
	'auth.sessions.revoke': 'Odjava jednog uređaja',
	'auth.sessions.revoke_others': 'Odjava ostalih uređaja',
	'auth.invalid_credentials': 'Odbijen token',
	'auth.unauthenticated': 'Zahtev bez prijave',
	'auth.forbidden': 'Zabranjen pristup',
	'account.delete': 'Brisanje naloga',
	'account.export': 'Zahtev za kopiju podataka',
	'account.email_change': 'Promena adrese',
	'account.email_confirm': 'Potvrda nove adrese',
	'invites.create': 'Nova pozivnica',
	'invites.revoke': 'Opozvana pozivnica',
	'household.invite': 'Poziv u domaćinstvo',
	'household.join': 'Ulazak u domaćinstvo',
	'household.leave': 'Napuštanje domaćinstva',
	'household.remove_member': 'Uklanjanje člana domaćinstva',
	'items.export': 'Izvoz stavki',
	'admin.overview': 'Pregled',
	'admin.users': 'Spisak korisnika',
	'admin.users.sign_out': 'Odjava korisnika sa svih uređaja',
	'admin.households': 'Spisak domaćinstava',
	'admin.invites': 'Spisak pozivnica',
	'admin.email': 'Red pošte',
	'admin.email.retry': 'Ponovno slanje pisma',
	'admin.email.retry_all': 'Ponovno slanje svih pisama',
	'admin.push': 'Obaveštenja na uređaju',
	'admin.jobs': 'Poslovi',
	'admin.jobs.run': 'Pokretanje posla',
	'admin.logs': 'Čitanje dnevnika',
	'admin.audit': 'Čitanje revizije',
	'http.server_error': 'Greška servera',
	'csrf.rejected': 'Odbijen zahtev (CSRF)',
	'proxy.untrusted': 'Zahtev preko nepouzdanog proksija'
};

/** An action's name in Serbian; the code itself for one this page doesn't know. */
export const auditAction = (action: string) => AUDIT_ACTIONS[action] ?? action;

/** The kinds of action to filter by: an action's start. */
export const AUDIT_GROUPS: { id: string; label: string }[] = [
	{ id: '', label: 'Sve' },
	{ id: 'auth', label: 'Prijava' },
	{ id: 'account', label: 'Nalog' },
	{ id: 'household', label: 'Domaćinstvo' },
	{ id: 'invites', label: 'Pozivnice' },
	{ id: 'admin', label: 'Administracija' },
	{ id: 'http', label: 'Greške' }
];

/** A user as the audit names them: name, else address, else a short ID. */
export const auditName = (u: AuditUser) => u.name || u.email || `obrisan nalog ${u.id.slice(-6)}`;

/** Why an event didn't succeed: its reason, else what its status means. */
export function auditReason(e: Pick<AuditEvent, 'action' | 'reason' | 'status'>): string {
	if (e.reason) return e.reason;

	const s = e.status ?? 0;
	if (s === 401) return e.action.startsWith('auth.login') ? 'pogrešna adresa, lozinka ili kod' : 'nije prijavljen';
	if (s === 403) return 'nema dozvolu';
	if (s === 404) return 'ne postoji';
	if (s === 409) return 'sukob sa postojećim podacima';
	if (s === 410) return 'isteklo';
	if (s === 422 || s === 400) return 'neispravni podaci';
	if (s === 429) return 'previše pokušaja';
	if (s >= 500) return 'greška servera';

	return '';
}
