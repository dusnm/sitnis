<script lang="ts">
	import ArchiveRestore from '@lucide/svelte/icons/archive-restore';
	import CalendarClock from '@lucide/svelte/icons/calendar-clock';
	import CloudUpload from '@lucide/svelte/icons/cloud-upload';
	import Database from '@lucide/svelte/icons/database';
	import HardDrive from '@lucide/svelte/icons/hard-drive';
	import History from '@lucide/svelte/icons/history';
	import ShieldCheck from '@lucide/svelte/icons/shield-check';
	import ShieldAlert from '@lucide/svelte/icons/shield-alert';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { ago, BACKUP_STALE_HOURS, backupHealth, backupTag, bytes, loadBackups, type BackupRepository, type Backups } from '#lib/admin.ts';
	import { count, dateTime } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';

	let data = $state<Backups | null>(null);
	let error = $state('');

	loadBackups()
		.then((d) => (data = d))
		.catch((err) => (error = message(err)));

	// The archives a repository shows before "Prikaži sve".
	const SHOWN = 8;
	let open = $state<Record<string, boolean>>({});

	const REPOS: Record<BackupRepository['name'], { title: string; note: string; icon: typeof HardDrive }> = {
		local: { title: 'Na ovom serveru', note: 'na istom disku kao podaci: za brzo vraćanje', icon: HardDrive },
		offsite: { title: 'Van servera', note: 'kopija koja preživi gubitak servera', icon: CloudUpload }
	};

	const newest = $derived(
		data?.repositories
			.flatMap((r) => r.archives.slice(0, 1))
			.map((a) => a.start)
			.sort()
			.at(-1)
	);
	const troubled = $derived(data?.repositories.filter((r) => backupHealth(r).kind === 'bad').length ?? 0);
	const stored = $derived(data?.repositories.reduce((s, r) => s + r.stored_bytes, 0) ?? 0);

	function duration(s: number): string {
		if (s < 60) return `${Math.max(1, Math.round(s))} s`;
		const m = Math.round(s / 60);

		return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${m % 60} min`;
	}

	/** The days kept, from borg's 30d. */
	function kept(k: string | undefined): string {
		const m = /^(\d+)d$/.exec(k ?? '');

		return m ? count(Number(m[1]), 'dan', 'dana', 'dana') : (k ?? '');
	}
</script>

<svelte:head><title>Rezervne kopije · Administracija · Sitniš</title></svelte:head>

<p class="muted intro">
	Šifrovane kopije baze i sačuvanih fajlova koje pravi <code>sitnisctl</code> pomoću borga, svake noći i pre svake nadogradnje. Server ih ne može da pročita: ovde je samo izveštaj koji
	<code>sitnisctl</code> ostavi posle svake kopije.
</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if !data}
	{#if !error}<Skeleton count={4} />{/if}
{:else if !data.available}
	<section class="card empty">
		<span class="chip warn" aria-hidden="true"><ShieldAlert size={20} /></span>
		<div>
			<h2>Nema izveštaja o kopijama</h2>
			<p class="muted">Kopije nisu podešene, ili još nijedna nije napravljena posle nadogradnje koja ovo donosi. Na serveru:</p>
			<pre><code>sudo prod/sitnisctl borg-init
sudo prod/sitnisctl timers
sudo prod/sitnisctl backup-report</code></pre>
			<p class="small muted">Prva dva podešavaju kopije i dnevni raspored, a treći odmah upisuje izveštaj o postojećim kopijama.</p>
		</div>
	</section>
{:else}
	<div class="stack">
		<div class="stats">
			<div class="card stat">
				<span class="chip" class:bad={troubled > 0} aria-hidden="true">
					{#if troubled}<ShieldAlert size={20} />{:else}<ShieldCheck size={20} />{/if}
				</span>
				<span class="label">Poslednja kopija</span>
				<span class="value">{newest ? ago(newest) : '—'}</span>
				{#if newest}<span class="sub" title={dateTime(newest)}>{dateTime(newest)}</span>{/if}
			</div>
			<div class="card stat">
				<span class="chip" aria-hidden="true"><History size={20} /></span>
				<span class="label">Čuvaju se</span>
				<span class="value">{kept(data.keep_within)}</span>
				<span class="sub">starije se brišu same</span>
			</div>
			<div class="card stat">
				<span class="chip" aria-hidden="true"><Database size={20} /></span>
				<span class="label">Zauzimaju</span>
				<span class="value">{stored ? bytes(stored) : '—'}</span>
				<span class="sub">šifrovano, sažeto, bez ponavljanja</span>
			</div>
		</div>

		{#each data.repositories as r (r.name)}
			{@const h = backupHealth(r)}
			{@const meta = REPOS[r.name] ?? { title: r.name, note: '', icon: HardDrive }}
			{@const Icon = meta.icon}
			{@const all = open[r.name] || r.archives.length <= SHOWN}
			<section class="card repo" aria-labelledby="repo-{r.name}">
				<div class="cardhead">
					<h2 id="repo-{r.name}"><Icon size={20} aria-hidden="true" /> {meta.title} <span class="status {h.kind}">{h.text}</span></h2>
					<span class="count" title="Kopija">{r.archives.length}</span>
				</div>
				<p class="small muted note">{meta.note}</p>

				{#if !r.readable}
					<div class="errbox">
						Borg nije mogao da pročita ovo spremište{r.outcome === 'failed' ? ', a poslednja kopija u njega nije uspela' : ''}. Na serveru: <code>sudo prod/sitnisctl backups</code>.
					</div>
				{:else if r.outcome === 'failed'}
					<div class="errbox">Poslednja kopija u ovo spremište nije uspela; dole su one koje jesu. Uzrok je u dnevniku servera: <code>journalctl -u sitnis-backup</code>.</div>
				{:else if h.text === 'zastarela'}
					<div class="errbox">Nijedna kopija u poslednjih {BACKUP_STALE_HOURS} sati: proverite raspored (<code>systemctl list-timers sitnis-backup.timer</code>).</div>
				{/if}

				{#if r.latest}
					{@const l = r.latest}
					<dl class="facts">
						<div><dt>Veličina</dt><dd>{bytes(l.original_bytes)}</dd></div>
						<div><dt>Sažeto</dt><dd>{bytes(l.compressed_bytes)}</dd></div>
						<div><dt>Dodala je</dt><dd>{bytes(l.added_bytes)}</dd></div>
						<div><dt>Fajlova</dt><dd>{l.files.toLocaleString('sr-Latn-RS')}</dd></div>
						<div><dt>Trajala je</dt><dd>{duration(l.duration_seconds)}</dd></div>
						{#if r.stored_bytes}<div><dt>Spremište</dt><dd>{bytes(r.stored_bytes)}</dd></div>{/if}
					</dl>
				{/if}

				{#if r.archives.length}
					<ul class="rows">
						{#each all ? r.archives : r.archives.slice(0, SHOWN) as a, i (a.name)}
							<li>
								<span class="chip sm" class:idle={i > 0} aria-hidden="true">
									{#if a.tag.startsWith('pre-upgrade')}<ArchiveRestore size={16} />{:else}<CalendarClock size={16} />{/if}
								</span>
								<span class="body">
									<span class="title">{dateTime(a.start)}</span>
									<span class="meta"><span>{backupTag(a.tag)}</span><span>{ago(a.start)}</span></span>
								</span>
								<span class="end small muted name">{a.name}</span>
							</li>
						{/each}
					</ul>
					{#if !all}
						<button class="btn ghost small more" onclick={() => (open[r.name] = true)}>Prikaži sve ({r.archives.length})</button>
					{/if}
				{/if}
			</section>
		{/each}

		{#if data.written_at}
			<p class="small muted">
				Izveštaj je napisan {dateTime(data.written_at)}. Kopiju vraća <code>sudo prod/sitnisctl restore IME</code> (aplikacija za to vreme ne radi).
			</p>
		{/if}
	</div>
{/if}

<style>
	.empty {
		display: flex;
		gap: 18px;
		align-items: flex-start;
	}

	.empty h2 {
		margin: 2px 0 6px;
		font-size: 1.0625rem;
	}

	.empty pre {
		margin: 12px 0;
		padding: 12px 16px;
		border-radius: var(--radius-sm);
		background: var(--surface-2);
		overflow-x: auto;
	}

	.repo .status {
		margin-left: 4px;
		font-size: 0.8125rem;
		font-weight: 500;
	}

	.note {
		margin: 6px 0 16px;
	}

	.repo .errbox {
		margin-bottom: 16px;
	}

	.facts {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(96px, 1fr));
		gap: 14px 20px;
		margin: 0 0 20px;
		padding: 16px 18px;
		border-radius: var(--radius-sm);
		background: var(--surface-2);
	}

	.facts div {
		display: grid;
		gap: 2px;
	}

	.facts dt {
		color: var(--muted);
		font-size: 0.8125rem;
	}

	.facts dd {
		margin: 0;
		font-family: var(--font-amount);
		font-weight: 600;
	}

	.name {
		font-family: var(--font-amount);
		font-size: 0.75rem;
	}

	/* The archive's name is the restore's argument: on a phone it goes
	   under the date instead of squeezing it. */
	@container (max-width: 560px) {
		.name {
			display: none;
		}
	}

	.more {
		margin-top: 10px;
	}
</style>
