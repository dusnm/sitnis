<script lang="ts">
	import Archive from '@lucide/svelte/icons/archive';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import Check from '@lucide/svelte/icons/check';
	import Clock from '@lucide/svelte/icons/clock';
	import Database from '@lucide/svelte/icons/database';
	import FileText from '@lucide/svelte/icons/file-text';
	import Gauge from '@lucide/svelte/icons/gauge';
	import GitBranch from '@lucide/svelte/icons/git-branch';
	import House from '@lucide/svelte/icons/house';
	import Image from '@lucide/svelte/icons/image';
	import Mail from '@lucide/svelte/icons/mail';
	import Minus from '@lucide/svelte/icons/minus';
	import MonitorSmartphone from '@lucide/svelte/icons/monitor-smartphone';
	import Receipt from '@lucide/svelte/icons/receipt';
	import Server from '@lucide/svelte/icons/server';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import Users from '@lucide/svelte/icons/users';
	import { backupProblem, bytes, cacheKind, JOBS, loadOverview, release, uptime, type CacheStats, type Overview } from '#lib/admin.ts';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import MemoryPanel from './MemoryPanel.svelte';
	import { count, dateTime } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';

	let o = $state<Overview | null>(null);
	let error = $state('');

	loadOverview()
		.then((d) => (o = d))
		.catch((err) => (error = message(err)));

	const features = $derived(
		o
			? [
					{ on: o.features.email, label: 'Slanje pošte' },
					{ on: o.features.push, label: 'Obaveštenja na uređaju' },
					{ on: o.features.price_refresh, label: 'Cenovnici' },
					{ on: o.features.monthly_reports, label: 'Mesečni izveštaji' },
					{ on: o.features.cache, label: 'Keš' },
					{ on: o.features.log_file, label: 'Dnevnik u datotekama' }
				]
			: []
	);

	/** What needs a look, each with where to look. */
	const attention = $derived.by(() => {
		if (!o) return [];
		const c = o.counts;
		const out: { text: string; href?: string; link?: string }[] = [];
		for (const p of o.backup_problems ?? []) out.push({ text: backupProblem(p), href: '/admin/backups', link: 'Rezervne kopije' });
		if (c.mail_failed)
			out.push({
				text: `${count(c.mail_failed, 'poruka nije poslata', 'poruke nisu poslate', 'poruka nije poslato')}`,
				href: '/admin/delivery?status=failed',
				link: 'Pošta'
			});
		if (o.failed_jobs.length)
			out.push({
				text: `Poslednji put nije uspelo: ${o.failed_jobs.map((j) => JOBS[j as keyof typeof JOBS]?.label ?? j).join(', ')}`,
				href: '/admin/jobs',
				link: 'Poslovi'
			});
		if (c.exports_stuck)
			out.push({
				text: `${count(c.exports_stuck, 'kopija podataka se', 'kopije podataka se', 'kopija podataka se')} priprema duže od sat vremena`,
				href: '/admin/jobs',
				link: 'Poslovi'
			});
		if (c.exports_failed)
			out.push({
				text: count(c.exports_failed, 'kopija podataka nije uspela', 'kopije podataka nisu uspele', 'kopija podataka nije uspelo'),
				href: '/admin/jobs',
				link: 'Poslovi'
			});

		return out;
	});

	// "1 član", "2,5 člana": an average of members.
	const members = (n: number) =>
		Number.isInteger(n) ? count(n, 'član', 'člana', 'članova') : `${n.toLocaleString('sr-Latn-RS', { maximumFractionDigits: 1 })} člana`;

	const reads = (k: CacheStats) => k.hits + k.misses;
	const share = (k: CacheStats) => (reads(k) ? Math.round((k.hits / reads(k)) * 100) : 0);
</script>

<svelte:head><title>Pregled · Administracija · Sitniš</title></svelte:head>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if !o}
	{#if !error}<Skeleton variant="card" count={3} />{/if}
{:else}
	{@const c = o.counts}
	<div class="stack">
		<section class="card glow server" aria-labelledby="server-title">
			<div class="who">
				<span class="chip big" aria-hidden="true"><Server size={24} /></span>
				<div class="body">
					<h2 id="server-title">Sitniš <span class="release" class:num={/^\d/.test(release(o.version))}>{release(o.version)}</span></h2>
					<div class="meta">
						<span class="status good">Radi</span>
						<span title={dateTime(o.started_at)}><Clock aria-hidden="true" /> bez prekida {uptime(o.started_at)}</span>
						<span title={o.schema_at ? `od ${dateTime(o.schema_at)}` : undefined}>
							<GitBranch aria-hidden="true" /> šema {o.schema || '—'}
						</span>
						<span><Database aria-hidden="true" /> baza {bytes(c.database_bytes)}</span>
					</div>
				</div>
			</div>
			<ul class="features" aria-label="Uključeno na serveru">
				{#each features as f (f.label)}
					<li class:on={f.on}>
						{#if f.on}<Check size={14} aria-hidden="true" />{:else}<Minus size={14} aria-hidden="true" />{/if}
						{f.label}<span class="sr-only">: {f.on ? 'uključeno' : 'isključeno'}</span>
					</li>
				{/each}
			</ul>
			<MemoryPanel />
		</section>

		{#if attention.length}
			<section class="card attention" aria-labelledby="attention-title">
				<div class="cardhead">
					<h2 id="attention-title"><TriangleAlert size={20} aria-hidden="true" /> Treba pogledati</h2>
				</div>
				<ul class="rows">
					{#each attention as a (a.text)}
						<li>
							<span class="chip sm warn" aria-hidden="true"><TriangleAlert size={16} /></span>
							<span class="body">{a.text}</span>
							{#if a.href}
								<a class="iconic small end" href={a.href}>{a.link} <ArrowRight size={16} aria-hidden="true" /></a>
							{/if}
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		<section aria-labelledby="accounts-title" class="stack">
			<h2 class="group" id="accounts-title">Nalozi</h2>
			<div class="stats">
				<div class="card stat">
					<span class="chip" aria-hidden="true"><Users size={20} /></span>
					<span class="label">Korisnici</span>
					<span class="value">{c.users}</span>
					<span class="sub">{c.verified_users} potvrđenih · {count(c.admins, 'administrator', 'administratora', 'administratora')}</span>
				</div>
				<div class="card stat">
					<span class="chip" aria-hidden="true"><House size={20} /></span>
					<span class="label">Domaćinstva</span>
					<span class="value">{c.households}</span>
					<span class="sub">
						{c.households ? `u proseku ${members(c.users / c.households)}` : 'još nijedno'}
					</span>
				</div>
				<div class="card stat">
					<span class="chip" aria-hidden="true"><MonitorSmartphone size={20} /></span>
					<span class="label">Prijavljeni uređaji</span>
					<span class="value">{c.active_sessions}</span>
					<span class="sub">{c.push_subscriptions} prima obaveštenja</span>
				</div>
				<div class="card stat">
					<span class="chip" aria-hidden="true"><Receipt size={20} /></span>
					<span class="label">Troškovi</span>
					<span class="value">{c.expenses.toLocaleString('sr-Latn-RS')}</span>
					<span class="sub">u svim domaćinstvima</span>
				</div>
			</div>
		</section>

		<section aria-labelledby="storage-title" class="stack">
			<h2 class="group" id="storage-title">Skladište i pošta</h2>
			<div class="stats">
				<div class="card stat">
					<span class="chip" aria-hidden="true"><FileText size={20} /></span>
					<span class="label">Mesečni izveštaji</span>
					<span class="value">{bytes(c.report_bytes)}</span>
					<span class="sub">{count(c.report_files, 'datoteka', 'datoteke', 'datoteka')}</span>
				</div>
				<div class="card stat">
					<span class="chip" aria-hidden="true"><Archive size={20} /></span>
					<span class="label">Kopije podataka</span>
					<span class="value">{bytes(c.export_bytes)}</span>
					<span class="sub">{count(c.export_files, 'datoteka', 'datoteke', 'datoteka')} · čuvaju se 7 dana</span>
				</div>
				<div class="card stat">
					<span class="chip" aria-hidden="true"><Image size={20} /></span>
					<span class="label">Fotografije profila</span>
					<span class="value">{c.photos}</span>
					<span class="sub">od {count(c.users, 'korisnika', 'korisnika', 'korisnika')}</span>
				</div>
				<div class="card stat">
					<span class="chip" class:bad={c.mail_failed > 0} aria-hidden="true"><Mail size={20} /></span>
					<span class="label">Poslata pošta, 30 dana</span>
					<span class="value">{c.mail_sent}</span>
					<span class="sub">
						{c.mail_queued} na čekanju ·
						{#if c.mail_failed}<a href="/admin/delivery?status=failed">{c.mail_failed} odbačeno</a>{:else}0 odbačeno{/if}
					</span>
				</div>
			</div>
		</section>

		{#if o.cache.length}
			<section class="card stack" aria-labelledby="cache-title">
				<div class="cardhead">
					<h2 id="cache-title"><Gauge size={20} aria-hidden="true" /> Keš od pokretanja</h2>
					<span class="small muted">pogoci među čitanjima</span>
				</div>
				<ul class="rows cache">
					{#each o.cache as k (k.kind)}
						<li>
							<span class="chip sm" class:idle={!reads(k)} aria-hidden="true"><Database size={16} /></span>
							<span class="body">
								<span class="title">{cacheKind(k.kind)}</span>
								<span class="meter" role="meter" aria-valuenow={share(k)} aria-valuemin={0} aria-valuemax={100} aria-label="Pogoci: {cacheKind(k.kind)}">
									<span style:width="{share(k)}%"></span>
								</span>
								<span class="meta">
									<span>{count(k.entries, 'zapis', 'zapisa', 'zapisa')}</span>
									<span>{count(reads(k), 'čitanje', 'čitanja', 'čitanja')}</span>
									<span>{count(k.hits, 'pogodak', 'pogotka', 'pogodaka')}</span>
								</span>
							</span>
							<span class="end num rate">{reads(k) ? `${share(k)}%` : '—'}</span>
						</li>
					{/each}
				</ul>
			</section>
		{/if}
	</div>
{/if}

<style>
	.server {
		display: grid;
		gap: 22px;
		padding: 26px 28px;
	}

	.who {
		display: flex;
		align-items: center;
		gap: 18px;
	}

	.who h2 {
		margin: 0 0 8px;
		font-size: 1.25rem;
	}

	.who .body {
		min-width: 0;
	}

	.chip.big {
		width: 54px;
		height: 54px;
		border-radius: 14px;
	}

	.features {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.features li {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		padding: 5px 13px 5px 10px;
		border: 1px solid var(--border);
		border-radius: 999px;
		color: var(--muted);
		font-size: 0.8125rem;
	}

	.features li.on {
		border-color: transparent;
		background: var(--accent-soft);
		color: var(--accent-strong);
		font-weight: 550;
	}

	.attention {
		border-color: color-mix(in srgb, var(--warn) 35%, var(--border));
	}

	.attention h2 :global(.lucide-icon) {
		color: var(--warn);
	}

	/* Closer to its cards than to the ones above; padding, since a
	   margin would collapse into the section's. */
	h2.group {
		margin: 0 0 -10px;
		padding: 18px 0 0 2px;
		color: var(--muted);
		font-size: 0.8125rem;
		font-weight: 650;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}

	.release {
		font-weight: 600;
		color: var(--accent-strong);
	}

	.cache .meter {
		max-width: 420px;
		margin: 4px 0;
	}

	.rate {
		min-width: 4ch;
		font-weight: 650;
		text-align: right;
	}
</style>
