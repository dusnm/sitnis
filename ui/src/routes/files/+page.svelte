<script lang="ts">
	import FileArchive from '@lucide/svelte/icons/file-archive';
	import FileText from '@lucide/svelte/icons/file-text';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import { date, dateTime } from '#lib/format.ts';
	import { downloadable, downloadExport, fileSize, pending, requestExport, watchExports } from '#lib/exports.ts';
	import { canShareFiles, downloadReport, listReports, reportMonth, shareReport } from '#lib/inbox.svelte.ts';
	import { message } from '#lib/messages.ts';
	import type { DataExport, MonthlyReport, PageMeta } from '#lib/types.ts';

	const PAGE = 10;

	// The page lives in the URL, so it survives a reload and Back.
	const offset = $derived(Math.max(0, Number(page.url.searchParams.get('offset')) || 0));

	let list = $state<MonthlyReport[]>([]);
	let meta = $state<PageMeta | null>(null);
	let loading = $state(true);
	let error = $state('');
	let busy = $state('');
	const share = canShareFiles();

	$effect(() => {
		const off = offset;
		let cancelled = false;
		loading = true;
		listReports(PAGE, off)
			.then((r) => {
				if (cancelled) return;
				list = r.data;
				meta = r.meta;
			})
			.catch((err) => {
				if (!cancelled) error = message(err);
			})
			.finally(() => {
				if (!cancelled) loading = false;
			});

		return () => (cancelled = true);
	});

	const total = $derived(meta?.total ?? 0);
	const pages = $derived(Math.max(1, Math.ceil(total / PAGE)));
	const current = $derived(Math.floor(offset / PAGE) + 1);

	function go(off: number) {
		goto(off > 0 ? `?offset=${off}` : page.url.pathname);
	}

	const details = (r: MonthlyReport) =>
		[r.scope === 'own' ? 'Samo vaši troškovi' : 'Celo domaćinstvo', r.created_at && `napravljen ${dateTime(r.created_at)}`]
			.filter(Boolean)
			.join(' · ');

	async function run(key: string, fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		busy = key;
		error = dataError = '';
		try {
			await fn();
		} catch (err) {
			fail(message(err));
		} finally {
			busy = '';
		}
	}

	// Copies of the user's data: watched every few seconds while one is
	// being prepared; asking for one starts watching again.
	let exports = $state<DataExport[]>([]);
	let exportsLoading = $state(true);
	let dataError = $state('');
	let watch = $state(0);
	const preparing = $derived(pending(exports));

	$effect(() => {
		watch;
		return watchExports(
			(l) => {
				exports = l;
				exportsLoading = false;
			},
			(err) => {
				dataError = message(err);
				exportsLoading = false;
			}
		);
	});

	const ask = () =>
		run(
			'export',
			async () => {
				const e = await requestExport();
				exports = [e, ...exports.filter((x) => x.id !== e.id)];
				watch++;
			},
			(msg) => (dataError = msg)
		);

	// From the inbox or Settings (#podaci): once the lists above have their
	// height, bring the section into view.
	let scrolled = false;
	$effect(() => {
		if (scrolled || loading || exportsLoading) return;
		scrolled = true;
		if (page.url.hash === '#podaci') document.getElementById('podaci')?.scrollIntoView({ block: 'start' });
	});
</script>

<svelte:head><title>Datoteke · Sitniš</title></svelte:head>

<h1>Datoteke</h1>

<h2>Mesečni izveštaji</h2>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if loading && !meta}
	<Skeleton count={3} />
{:else if total === 0}
	<section class="card">
		<EmptyState title="Još nema izveštaja" icon={FileText}>
			Prvog u mesecu Sitniš napravi PDF sa svim troškovima iz prethodnog meseca i javi vam u obaveštenjima.
		</EmptyState>
	</section>
{:else}
	<ul class="entries">
		{#each list as r (r.id)}
			<li class="card report">
				<span class="icon" aria-hidden="true">
					<FileText size={22} />
				</span>
				<div class="what">
					<strong>{reportMonth(r)}</strong>
					<span class="small muted">{details(r)}</span>
				</div>
				<div class="actions">
					{#if share}
						<button class="btn small primary" disabled={!!busy} onclick={() => run(`share:${r.id}`, () => shareReport(r))}>
							{#if busy === `share:${r.id}`}<span class="spinner"></span>{/if}
							Otvori
						</button>
					{/if}
					<button class="btn small" class:primary={!share} disabled={!!busy} onclick={() => run(`pdf:${r.id}`, () => downloadReport(r))}>
						{#if busy === `pdf:${r.id}`}<span class="spinner"></span>{/if}
						Preuzmi PDF
					</button>
				</div>
			</li>
		{/each}
	</ul>
	{#if pages > 1}
		<nav class="row pager" aria-label="Strane">
			<button class="btn small" disabled={current <= 1 || loading} onclick={() => go(offset - PAGE)}><ChevronLeft size={16} aria-hidden="true" /> Noviji</button>
			<span class="small muted">Strana {current} od {pages}</span>
			<button class="btn small" disabled={current >= pages || loading} onclick={() => go(offset + PAGE)}>Stariji <ChevronRight size={16} aria-hidden="true" /></button>
		</nav>
	{/if}
{/if}

<p class="small muted">Šta izveštaj obuhvata i obaveštenja na uređaju birate u <a href="/settings#izvestaji">podešavanjima</a>.</p>

<section id="podaci" aria-labelledby="podaci-title">
	<h2 id="podaci-title">Vaši podaci</h2>
	<div class="card stack">
		<p class="small muted">
			Kopija svih vaših ličnih podataka u Sitnišu, kao ZIP sa datotekama JSON, CSV i PDF. Obično je spremna za nekoliko
			minuta i tada vam javimo u obaveštenjima; čuva se 7 dana. Možete je zatražiti jednom dnevno.
		</p>

		{#if dataError}<div class="alert" role="alert">{dataError}</div>{/if}

		<div>
			<button class="btn primary" disabled={!!busy || preparing || exportsLoading} onclick={ask}>
				{#if busy === 'export'}<span class="spinner"></span>{/if}
				Zatražite svoje podatke
			</button>
		</div>

		{#if exports.length}
			<ul class="list" aria-live="polite">
				{#each exports as e (e.id)}
					<li class="export">
						<span class="icon" aria-hidden="true"><FileArchive size={22} /></span>
						<div class="what">
							{#if e.status === 'pending'}
								<strong><span class="spinner" aria-hidden="true"></span> Priprema se…</strong>
							{:else if e.status === 'failed'}
								<strong class="failed">Nije uspelo — pokušajte ponovo</strong>
							{:else if downloadable(e)}
								<strong>Spremno — preuzmite do {e.expires_at ? date(e.expires_at) : ''}</strong>
							{:else}
								<strong class="muted">Isteklo</strong>
							{/if}
							<span class="small muted">
								{[`zatraženo ${dateTime(e.requested_at)}`, downloadable(e) && e.size ? fileSize(e.size) : ''].filter(Boolean).join(' · ')}
							</span>
						</div>
						{#if downloadable(e)}
							<div class="actions">
								<button
									class="btn small primary"
									disabled={!!busy}
									onclick={() => run(`zip:${e.id}`, () => downloadExport(e), (msg) => (dataError = msg))}
								>
									{#if busy === `zip:${e.id}`}<span class="spinner"></span>{/if}
									Preuzmi
								</button>
							</div>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</section>

<style>
	.entries {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		gap: 10px;
	}

	.entries > li {
		padding: 12px 16px;
	}

	h2 {
		margin-top: 28px;
	}

	h1 + h2 {
		margin-top: 0;
	}

	/* :where() keeps .stack's spacing between blocks. */
	#podaci :where(p) {
		margin: 0;
	}

	/* Below the sticky header when scrolled to. */
	#podaci {
		scroll-margin-top: 80px;
	}

	.export {
		display: flex;
		align-items: center;
		gap: 12px;
		flex-wrap: wrap;
		padding: 12px 0;
	}

	.export:last-child {
		padding-bottom: 0;
	}

	.export .spinner {
		width: 14px;
		height: 14px;
	}

	.failed {
		color: var(--danger);
	}

	.pager {
		justify-content: center;
		margin-top: 12px;
	}

	.report {
		display: flex;
		align-items: center;
		gap: 12px;
		flex-wrap: wrap;
	}

	.icon {
		display: grid;
		place-items: center;
		flex: none;
		width: 40px;
		height: 40px;
		border-radius: 50%;
		background: var(--surface-2);
		color: var(--muted);
	}


	.what {
		display: grid;
		gap: 2px;
		flex: 1;
		min-width: 160px;
	}

	.actions {
		display: flex;
		gap: 8px;
		margin-left: auto;
	}
</style>
