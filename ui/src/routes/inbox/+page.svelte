<script lang="ts">
	import Banknote from '@lucide/svelte/icons/banknote';
	import BellOff from '@lucide/svelte/icons/bell-off';
	import FileArchive from '@lucide/svelte/icons/file-archive';
	import FileText from '@lucide/svelte/icons/file-text';
	import Receipt from '@lucide/svelte/icons/receipt';
	import Sparkles from '@lucide/svelte/icons/sparkles';
	import Split from '@lucide/svelte/icons/split';
	import X from '@lucide/svelte/icons/x';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import { date, dateTime, money } from '#lib/format.ts';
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

	const known = new Set(['monthly_report', 'expense_assigned', 'expense_split', 'data_export', 'app_updated', 'cheque_due']);

	function title(n: Notification): string {
		if (n.kind === 'monthly_report' && n.report) return `Mesečni izveštaj za ${reportMonth(n.report)} je spreman`;
		if (n.kind === 'expense_assigned' && n.expense) {
			const what = [n.expense.merchant, money(n.expense.total, n.expense.currency)].filter(Boolean).join(', ');
			return `${n.actor?.display_name ?? 'Bivši član'} je dodao/la trošak za vas: ${what}`;
		}

		if (n.kind === 'expense_split' && n.expense) {
			const what = [
				n.expense.merchant,
				n.expense.portion !== undefined && `vaš deo ${money(n.expense.portion, n.expense.currency)}`
			]
				.filter(Boolean)
				.join(', ');
			return `${n.actor?.display_name ?? 'Bivši član'} je raspodelio/la račun i na vas: ${what}`;
		}

		if (n.kind === 'cheque_due' && n.expense) {
			const c = n.cheque;
			const what = [n.expense.merchant, c && money(c.amount, n.expense.currency)].filter(Boolean).join(', ');
			return `Sutra se može unovčiti ček${c ? ` ${c.n} od ${c.count}` : ''}${what ? `: ${what}` : ''}`;
		}

		if (n.kind === 'data_export') return 'Vaši podaci su spremni za preuzimanje';
		if (n.kind === 'app_updated') return `Sitniš je ažuriran na verziju ${n.app_version ?? ''}`.trim();

		// A kind this version doesn't know: the server is newer than the app.
		return 'Novo obaveštenje';
	}
</script>

<svelte:head><title>Obaveštenja · Sitniš</title></svelte:head>

<h1>Obaveštenja</h1>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if loading}
	<Skeleton count={3} />
{:else if list.length === 0}
	<section class="card">
		<EmptyState title="Nema obaveštenja" icon={BellOff}>
			Prvog u mesecu ovde stiže izveštaj o troškovima za prethodni mesec, kao PDF, a i vest kada neko iz domaćinstva doda
			trošak za vas.
		</EmptyState>
	</section>
{:else}
	<ul class="entries">
		{#each list as n (n.id)}
			<li class="card note" class:unread={!n.read_at}>
				<span class="icon" aria-hidden="true">
					{#if n.kind === 'expense_assigned'}<Receipt size={22} />{:else if n.kind === 'expense_split'}<Split size={22} />{:else if n.kind === 'data_export'}<FileArchive size={22} />{:else if n.kind === 'app_updated'}<Sparkles size={22} />{:else if n.kind === 'cheque_due'}<Banknote size={22} />{:else}<FileText size={22} />{/if}
				</span>
				<div class="what">
					<strong>{title(n)}</strong>
					<span class="small muted">
						{[
							dateTime(n.created_at),
							n.report?.scope === 'own' && 'samo vaši troškovi',
							n.export?.expires_at && `preuzmite do ${date(n.export.expires_at)}`,
							n.cheque && `datum na čeku ${date(n.cheque.due_on)}`,
							!known.has(n.kind) && 'osvežite aplikaciju da vidite više'
						]
							.filter(Boolean)
							.join(' · ')}
					</span>
				</div>
				{#if n.expense}
					<div class="actions">
						<a class="btn small primary" href={`/expenses/${n.expense.id}`}>Otvori</a>
					</div>
				{:else if n.kind === 'data_export'}
					<div class="actions">
						<a class="btn small primary" href="/files#podaci">Otvori</a>
					</div>
				{:else if n.kind === 'app_updated'}
					<div class="actions">
						<a class="btn small primary" href="/whats-new">Šta je novo</a>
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
					<X size={18} aria-hidden="true" />
				</button>
			</li>
		{/each}
	</ul>
	{#if list.some((n) => n.report)}
		<p class="small muted">Uklonjeno obaveštenje ne briše izveštaj: svi izveštaji su u <a href="/files">Datotekama</a>.</p>
	{/if}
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

</style>
