<script lang="ts">
	import FileText from '@lucide/svelte/icons/file-text';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import { dateTime } from '#lib/format.ts';
	import { canShareFiles, downloadReport, listReports, reportMonth, shareReport } from '#lib/inbox.svelte.ts';
	import { message } from '#lib/messages.ts';
	import type { MonthlyReport, PageMeta } from '#lib/types.ts';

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

	async function run(key: string, fn: () => Promise<void>) {
		busy = key;
		error = '';
		try {
			await fn();
		} catch (err) {
			error = message(err);
		} finally {
			busy = '';
		}
	}
</script>

<svelte:head><title>Izveštaji · Sitniš</title></svelte:head>

<h1>Izveštaji</h1>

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
