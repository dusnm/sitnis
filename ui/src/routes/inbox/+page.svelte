<script lang="ts">
	import Skeleton from '#lib/components/Skeleton.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import { dateTime, money } from '#lib/format.ts';
	import {
		canShareFiles,
		dismissNotification,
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

	const dismiss = (n: Notification) =>
		run(`dismiss:${n.id}`, async () => {
			await dismissNotification(n);
			list = list.filter((x) => x.id !== n.id);
		});

	function title(n: Notification): string {
		if (n.kind === 'monthly_report' && n.report) return `Mesečni izveštaj za ${reportMonth(n.report)} je spreman`;
		if (n.kind === 'expense_assigned' && n.expense) {
			const what = [n.expense.merchant, money(n.expense.total, n.expense.currency)].filter(Boolean).join(', ');
			return `${n.actor?.display_name ?? 'Bivši član'} je dodao/la trošak za vas: ${what}`;
		}

		return 'Obaveštenje';
	}
</script>

<svelte:head><title>Obaveštenja · Sitniš</title></svelte:head>

<h1>Obaveštenja</h1>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if loading}
	<Skeleton count={3} />
{:else if list.length === 0}
	<section class="card">
		<EmptyState title="Nema obaveštenja">
			Prvog u mesecu ovde stiže izveštaj o troškovima za prethodni mesec, kao PDF, a i vest kada neko iz domaćinstva doda
			trošak za vas.
		</EmptyState>
	</section>
{:else}
	<ul class="entries">
		{#each list as n (n.id)}
			<li class="card note" class:unread={!n.read_at}>
				<span class="icon" aria-hidden="true">
					<svg viewBox="0 0 24 24" width="22" height="22"><path d="M7 3h7l4 4v14H7Z M14 3v4h4 M10 12h5 M10 15.5h5 M10 19h3" /></svg>
				</span>
				<div class="what">
					<strong>{title(n)}</strong>
					<span class="small muted">{dateTime(n.created_at) + (n.report?.scope === 'own' ? ' · samo vaši troškovi' : '')}</span>
				</div>
				{#if n.expense}
					<div class="actions">
						<a class="btn small primary" href={`/expenses/${n.expense.id}`}>Otvori</a>
					</div>
				{:else if n.report}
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
				<button
					class="dismiss"
					title="Ukloni obaveštenje"
					aria-label={`Ukloni obaveštenje: ${title(n)}`}
					disabled={!!busy}
					onclick={() => dismiss(n)}
				>
					<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
				</button>
			</li>
		{/each}
	</ul>
	<p class="small muted">
		Svi dosadašnji izveštaji su u <a href="/reports">Izveštaji</a>, i kada obaveštenje uklonite.
	</p>
{/if}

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

	.dismiss {
		display: grid;
		place-items: center;
		flex: none;
		width: 32px;
		height: 32px;
		padding: 0;
		border: 0;
		border-radius: 50%;
		background: none;
		color: var(--muted);
		cursor: pointer;
	}

	.dismiss:hover {
		background: var(--surface-2);
		color: var(--text);
	}

	.dismiss svg {
		fill: none;
		stroke: currentColor;
		stroke-width: 2;
		stroke-linecap: round;
	}
</style>
