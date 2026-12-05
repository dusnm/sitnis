<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import { dateTime } from '#lib/format.ts';
	import {
		canShareFiles,
		downloadReport,
		inbox,
		listNotifications,
		markAllRead,
		reportMonth,
		shareReport
	} from '#lib/inbox.svelte.ts';
	import { message } from '#lib/messages.ts';
	import type { MonthlyReport, Notification } from '#lib/types.ts';

	let list = $state<Notification[]>([]);
	let loading = $state(true);
	let error = $state('');
	let busy = $state('');
	const share = canShareFiles();

	// Opening the inbox reads it: the list keeps showing what was new.
	$effect(() => {
		listNotifications()
			.then(async (l) => {
				list = l;
				if (inbox.unread || l.some((n) => !n.read_at)) await markAllRead();
			})
			.catch((err) => (error = message(err)))
			.finally(() => (loading = false));
	});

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

	const title = (n: Notification) =>
		n.kind === 'monthly_report' && n.report ? `Mesečni izveštaj za ${reportMonth(n.report)} je spreman` : 'Obaveštenje';
</script>

<svelte:head><title>Obaveštenja · Sitniš</title></svelte:head>

<h1>Obaveštenja</h1>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if loading}
	<p class="muted"><span class="spinner"></span> Učitavanje…</p>
{:else if list.length === 0}
	<section class="card">
		<EmptyState title="Nema obaveštenja">
			Prvog u mesecu ovde stiže izveštaj o troškovima za prethodni mesec, kao PDF.
		</EmptyState>
	</section>
{:else}
	<ul class="card list">
		{#each list as n (n.id)}
			<li class="note" class:unread={!n.read_at}>
				<span class="icon" aria-hidden="true">
					<svg viewBox="0 0 24 24" width="22" height="22"><path d="M7 3h7l4 4v14H7Z M14 3v4h4 M10 12h5 M10 15.5h5 M10 19h3" /></svg>
				</span>
				<div class="what">
					<strong>{title(n)}</strong>
					<span class="small muted">
						{dateTime(n.created_at)}{#if n.report?.scope === 'own'} · samo vaši troškovi{/if}
					</span>
				</div>
				{#if n.report}
					{@const r = n.report as MonthlyReport}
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
				{/if}
			</li>
		{/each}
	</ul>
	<p class="small muted">
		Ko je obuhvaćen izveštajem birate u <a href="/settings#izvestaji">podešavanjima</a>, gde su i svi dosadašnji izveštaji.
	</p>
{/if}

<style>
	.note {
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

	.unread .icon {
		background: var(--accent-soft);
		color: var(--accent);
	}

	.icon svg {
		fill: none;
		stroke: currentColor;
		stroke-width: 1.8;
		stroke-linecap: round;
		stroke-linejoin: round;
	}

	.what {
		display: grid;
		gap: 2px;
		flex: 1;
		min-width: 200px;
	}

	.actions {
		display: flex;
		gap: 8px;
		margin-left: auto;
	}
</style>
