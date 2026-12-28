<script lang="ts">
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import BigMoney from '#lib/components/BigMoney.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get } from '#lib/api.ts';
	import ExpenseRow from '#lib/components/ExpenseRow.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ExpensesHeader from '#lib/components/ExpensesHeader.svelte';
	import ExportButton from '#lib/components/ExportButton.svelte';
	import FilterPanel from '#lib/components/FilterPanel.svelte';
	import BookmarkedToggle from '#lib/components/BookmarkedToggle.svelte';
	import ListTotal from '#lib/components/ListTotal.svelte';
	import { own } from '#lib/outside.ts';
	import { activeCount, filterQuery, filterSearch, readFilters, type Filters } from '#lib/filters.ts';
	import { rateNote, sumOn } from '#lib/rates.svelte.ts';
	import { viewCurrency } from '#lib/view.svelte.ts';
	import { count, monthKey, monthLabel } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Expense, PageMeta } from '#lib/types.ts';
	import { matches, moveRow, skip } from '#lib/shortcuts.ts';

	const PAGE = 20;

	// The filters (shared with Stavke) and the page live in the URL, so
	// they survive a reload and the back button.
	const applied = $derived(readFilters(page.url.searchParams));
	const offset = $derived(Math.max(0, Number(page.url.searchParams.get('offset')) || 0));

	let expenses = $state<Expense[]>([]);
	let meta = $state<PageMeta | null>(null);
	let loading = $state(true);
	let error = $state('');
	let showFilters = $state(false);

	$effect(() => {
		const query = { ...filterQuery(applied), limit: PAGE, offset: offset || undefined };
		loading = true;
		error = '';

		let cancelled = false;
		get<Expense[]>('/expenses', { query })
			.then(({ data, meta: m }) => {
				if (cancelled) return;
				expenses = data;
				meta = m ?? null;
			})
			.catch((err) => {
				if (!cancelled) error = message(err);
			})
			.finally(() => {
				if (!cancelled) loading = false;
			});

		return () => (cancelled = true);
	});

	function go(f: Filters, off = 0) {
		goto(filterSearch(f, off) || page.url.pathname, { reset: off !== offset });
	}

	const active = $derived(activeCount(applied));
	// Sorted by amount, the list isn't in months.
	const byTime = $derived(!applied.sort || applied.sort === 'oldest');

	const total = $derived(meta?.total ?? 0);
	const pages = $derived(Math.max(1, Math.ceil(total / PAGE)));
	const current = $derived(Math.floor(offset / PAGE) + 1);

	// Months in the list's order, each with its expenses and their amounts
	// (currency, amount, day); one group without a name when sorted by
	// amount. A month cut by the page's edge has no total: it would be part
	// of one.
	const months = $derived.by(() => {
		const out: { key: string; label: string; expenses: Expense[]; totals: [string, number, string][]; partial: boolean }[] =
			[];
		for (const e of expenses) {
			const key = byTime ? monthKey(e.issued_at) : 'all';
			let m = out.at(-1);
			if (!m || m.key !== key) {
				m = { key, label: byTime ? monthLabel(e.issued_at) : '', expenses: [], totals: [], partial: false };
				out.push(m);
			}

			m.expenses.push(e);
			m.totals.push([e.currency, e.portion ?? own(e), e.issued_at]);
		}

		if (out.length && offset > 0) out[0].partial = true;
		if (out.length && offset + expenses.length < total) out[out.length - 1].partial = true;

		return out;
	});

	// A month's total in the user's currency, each expense converted at its
	// own day's rate; amounts without a rate follow in their own currency.
	const monthTotal = (totals: [string, number, string][]) => sumOn(totals, viewCurrency());

	const shared = $derived((session.household?.members.length ?? 0) > 1);

	// J and K go down and up the list; Enter opens the expense, M or Ctrl+D
	// stars it (ExpenseRow).
	function rowKeys(e: KeyboardEvent) {
		if (skip(e)) return;
		const step = matches(e, 'next') ? 1 : matches(e, 'previous') ? -1 : 0;
		if (step && moveRow(step)) e.preventDefault();
	}
</script>

<svelte:window onkeydown={rowKeys} />

<svelte:head><title>Troškovi · Sitniš</title></svelte:head>

<ExpensesHeader view="expenses">
	{#snippet extra()}
		<BookmarkedToggle {applied} onchange={(f) => go(f)} />
		<button class="btn small filters-toggle" onclick={() => (showFilters = !showFilters)} aria-expanded={showFilters}>
			Filteri{#if active}&nbsp;<span class="badge">{active}</span>{/if}
		</button>
		<ExportButton {applied} onerror={(m) => (error = m)} />
	{/snippet}
</ExpensesHeader>

<FilterPanel view="expenses" {applied} open={showFilters} onapply={(f) => go(f)} />

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if loading && !expenses.length}
	<Skeleton count={6} />
{:else if !expenses.length && !error}
	<div class="card">
		{#if applied.bookmarked && active === 1}
			<EmptyState title="Još nema obeleženih računa">
				Otvorite račun i izaberite <strong>Obeleži</strong>, pa ga ovde lako nađete, npr. zbog garancije.
			</EmptyState>
		{:else if active}
			<EmptyState title="Nema računa za ove filtere">Probajte šire filtere.</EmptyState>
		{:else}
			<EmptyState title="Još nema troškova">
				Skenirajte QR kod sa fiskalnog računa ili <a href="/expenses/new">dodajte trošak ručno</a>.
			</EmptyState>
		{/if}
	</div>
{:else}
	{#if active}
		<!-- By the day of purchase: Statistika counts installments when paid. -->
		<ListTotal label={`${count(total, 'račun', 'računa', 'računa')} · po datumu kupovine`} sums={meta?.sums ?? []} member={applied.owner} {loading} />
	{/if}
	<div class="stack" class:dim={loading}>
		{#each months as m (m.key)}
			<section>
				<div class="spread month" class:bare={!m.label}>
					{#if m.label}<h2>{m.label}</h2>{/if}
					{#if m.label && !m.partial}
						{@const t = monthTotal(m.totals)}
						<span
							class="num muted"
							title={m.totals.some(([c]) => c !== viewCurrency())
								? rateNote(viewCurrency())
								: undefined}
						>
							<span class="small">kupljeno</span>
							{#if t.loading}<span class="spinner"></span>{:else if t.main}<BigMoney amount={t.main.amount} currency={t.main.currency} suffix={t.main.converted ? ' *' : ''} />{/if}{#if !t.loading && t.rest.length}{t.main ? ' · ' : ''}{t.rest.join(' · ')}{/if}
						</span>
					{/if}
				</div>
				<ul class="list card flush">
					{#each m.expenses as e (e.id)}
						<li><ExpenseRow expense={e} {shared} member={applied.owner} /></li>
					{/each}
				</ul>
			</section>
		{/each}

		{#if pages > 1}
			<nav class="row pager" aria-label="Strane">
				<button class="btn small" disabled={current <= 1 || loading} onclick={() => go(applied, offset - PAGE)}><ChevronLeft size={16} aria-hidden="true" /> Novije</button>
				<span class="small muted">Strana {current} od {pages}</span>
				<button class="btn small" disabled={current >= pages || loading} onclick={() => go(applied, offset + PAGE)}>Starije <ChevronRight size={16} aria-hidden="true" /></button>
			</nav>
		{/if}
	</div>
{/if}

<style>
	.month {
		margin-bottom: 8px;
	}

	.filters-toggle {
		display: none;
	}

	.bare {
		display: none;
	}

	@media (max-width: 720px) {
		.filters-toggle {
			display: inline-flex;
			justify-content: center;
		}
	}

	.pager {
		justify-content: center;
	}

	.dim {
		opacity: 0.6;
		transition: opacity 0.15s;
	}

	.month h2 {
		margin: 0;
		text-transform: capitalize;
	}

	.flush {
		padding: 0;
		overflow: hidden;
	}
</style>
