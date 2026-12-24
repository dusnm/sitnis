<script lang="ts">
	import AlarmClock from '@lucide/svelte/icons/alarm-clock';
	import Archive from '@lucide/svelte/icons/archive';
	import Banknote from '@lucide/svelte/icons/banknote';
	import CalendarClock from '@lucide/svelte/icons/calendar-clock';
	import CircleCheck from '@lucide/svelte/icons/circle-check';
	import CircleX from '@lucide/svelte/icons/circle-x';
	import Eraser from '@lucide/svelte/icons/eraser';
	import FileText from '@lucide/svelte/icons/file-text';
	import History from '@lucide/svelte/icons/history';
	import Image from '@lucide/svelte/icons/image';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import Mail from '@lucide/svelte/icons/mail';
	import Play from '@lucide/svelte/icons/play';
	import Receipt from '@lucide/svelte/icons/receipt';
	import Repeat from '@lucide/svelte/icons/repeat';
	import Tags from '@lucide/svelte/icons/tags';
	import { onDestroy } from 'svelte';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { ago, JOBS, loadJobs, runJob, type Job, type JobFacts, type JobName, type Jobs } from '#lib/admin.ts';
	import { count, date, dateTime, monthLabel } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';

	let data = $state<Jobs | null>(null);
	let busy = $state<string | null>(null);
	let error = $state('');
	let timer: ReturnType<typeof setTimeout> | undefined;

	async function load() {
		clearTimeout(timer);
		try {
			data = await loadJobs();
		} catch (err) {
			error = message(err);
		}

		// While a job runs, follow it.
		if (data?.jobs.some((j) => j.running)) timer = setTimeout(load, 3000);
	}

	load();
	onDestroy(() => clearTimeout(timer));

	async function run(j: Job) {
		busy = j.name;
		error = '';
		try {
			await runJob(j.name);
			await load();
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	const ICONS: Record<JobName, typeof Play> = {
		rates: Banknote,
		prices: Tags,
		monthly_reports: FileText,
		subscription_charges: Repeat,
		cheque_reminders: AlarmClock,
		data_exports: Archive,
		receipts: Receipt,
		subscription_icons: Image,
		email: Mail,
		session_purge: Eraser
	};

	function jobStatus(j: Job): { text: string; kind: '' | 'good' | 'bad' | 'live' } {
		if (!j.enabled) return { text: 'isključen', kind: '' };
		if (j.running) return { text: 'u toku', kind: 'live' };
		if (!j.tracked) return { text: 'po potrebi', kind: '' };
		if (!j.runs) return { text: 'još nije radio', kind: '' };
		if (j.last_error) return { text: 'greška', kind: 'bad' };

		return { text: 'uspeo', kind: 'good' };
	}

	const summary = $derived({
		ok: data?.jobs.filter((j) => jobStatus(j).kind === 'good').length ?? 0,
		bad: data?.jobs.filter((j) => jobStatus(j).kind === 'bad').length ?? 0,
		live: data?.jobs.filter((j) => j.running).length ?? 0
	});

	/** What the database says about a job, in a line. */
	function facts(j: Job, f: JobFacts): string {
		switch (j.name) {
			case 'rates':
				return f.rates_date
					? `Poslednja lista: ${date(f.rates_date)}${f.rates_fetched_at ? `, preuzeta ${dateTime(f.rates_fetched_at)}` : ''}`
					: 'Još nema kursne liste.';
			case 'prices':
				return f.prices_started_at
					? `Poslednje osvežavanje ${dateTime(f.prices_started_at)}: proveren${f.prices_checked === 1 ? '' : 'o'} ${f.prices_checked}, uvezeno ${f.prices_imported}, neuspelo ${f.prices_failed}, razvrstano ${f.prices_categorized}${f.prices_finished_at ? '' : ' (nije završeno)'}`
					: 'Cenovnici još nisu osvežavani.';
			case 'monthly_reports':
				return f.reports_month
					? `Poslednji: ${monthLabel(f.reports_month)}, ${count(f.reports_made, 'izveštaj', 'izveštaja', 'izveštaja')}`
					: 'Još nema izveštaja.';
			case 'data_exports':
				return `${f.exports_pending} u pripremi · ${f.exports_failed} neuspelih`;
			case 'receipts':
				return `${count(f.receipts_pending, 'račun čeka', 'računa čekaju', 'računa čeka')} na portal`;
			case 'subscription_icons':
				return `${count(f.icons_pending, 'ikonica čeka', 'ikonice čekaju', 'ikonica čeka')}`;
			case 'email':
				return 'Red poruka je na kartici Pošta.';
		}

		return '';
	}
</script>

<svelte:head><title>Poslovi · Administracija · Sitniš</title></svelte:head>

<p class="muted intro">
	Poslovi koje server obavlja u pozadini. Ishodi se pamte od poslednjeg pokretanja servera; ostalo je iz baze.
</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if !data}
	{#if !error}<Skeleton count={5} />{/if}
{:else}
	{@const f = data.facts}
	<div class="stack">
		<div class="stats">
			<div class="card stat">
				<span class="chip" aria-hidden="true"><CircleCheck size={20} /></span>
				<span class="label">Poslednji put uspeli</span>
				<span class="value">{summary.ok}</span>
			</div>
			<div class="card stat">
				<span class="chip" class:bad={summary.bad > 0} class:idle={!summary.bad} aria-hidden="true"><CircleX size={20} /></span>
				<span class="label">Sa greškom</span>
				<span class="value">{summary.bad}</span>
			</div>
			<div class="card stat">
				<span class="chip" class:idle={!summary.live} aria-hidden="true"><LoaderCircle size={20} /></span>
				<span class="label">U toku</span>
				<span class="value">{summary.live}</span>
			</div>
		</div>

		<section class="card" aria-label="Poslovi">
			<ul class="rows">
				{#each data.jobs as j (j.name)}
					{@const s = jobStatus(j)}
					{@const Icon = ICONS[j.name] ?? CalendarClock}
					<li class:off={!j.enabled}>
						<span class="chip sm" class:bad={s.kind === 'bad'} class:idle={s.kind === ''} aria-hidden="true"><Icon size={16} /></span>
						<span class="body">
							<span class="title">
								{JOBS[j.name]?.label ?? j.name}
								<span class="status {s.kind === 'live' ? 'good live' : s.kind}">{s.text}</span>
							</span>
							<span class="meta">
								<span><CalendarClock aria-hidden="true" /> {JOBS[j.name]?.when}</span>
								{#if j.last_finish}<span title={dateTime(j.last_finish)}><History aria-hidden="true" /> {ago(j.last_finish)}</span>{/if}
								{#if j.runs}
									<span>{count(j.runs, 'put', 'puta', 'puta')}{j.failures ? `, ${j.failures} neuspešno` : ''}</span>
								{/if}
							</span>
							{#if facts(j, f)}<span class="small fact">{facts(j, f)}</span>{/if}
							{#if j.name === 'data_exports' && f.export_error}<span class="errbox">{f.export_error}</span>{/if}
							{#if j.name === 'prices'}
								{#each f.price_sources.filter((p) => p.last_error) as p (p.source)}
									<span class="errbox">{p.source}: {p.last_error}</span>
								{/each}
							{/if}
							{#if j.last_error}<span class="errbox">{j.last_error}</span>{/if}
						</span>
						{#if j.runnable}
							<span class="end">
								<button class="btn small" disabled={j.running || busy === j.name} onclick={() => run(j)}>
									{#if j.running || busy === j.name}<span class="spinner"></span>{:else}<Play size={16} aria-hidden="true" />{/if}
									Pokreni sada
								</button>
							</span>
						{/if}
					</li>
				{/each}
			</ul>
		</section>
	</div>
{/if}

<style>
	.rows > li.off {
		opacity: 0.6;
	}

	.fact {
		color: var(--text);
	}
</style>
