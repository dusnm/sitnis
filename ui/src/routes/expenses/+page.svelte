<script lang="ts">
	import Skeleton from '#lib/components/Skeleton.svelte';
	import BigMoney from '#lib/components/BigMoney.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get } from '#lib/api.ts';
	import { categories } from '#lib/categories.svelte.ts';
	import ExpenseRow from '#lib/components/ExpenseRow.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ExpensesHeader from '#lib/components/ExpensesHeader.svelte';
	import ExportButton from '#lib/components/ExportButton.svelte';
	import FilterPanel from '#lib/components/FilterPanel.svelte';
	import { activeCount, filterQuery, filterSearch, readFilters, type Filters } from '#lib/filters.ts';
	import { convert, rates } from '#lib/rates.svelte.ts';
	import { viewCurrency } from '#lib/view.svelte.ts';
	import { count, money, monthKey, monthLabel } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Expense, PageMeta } from '#lib/types.ts';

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
		const query = { ...filterQuery(applied, categories.list), limit: PAGE, offset: offset || undefined };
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

	// Months in the list's order, each with its expenses and totals per
	// currency; one group without a name when sorted by amount. A month
	// cut by the page's edge has no total: it would be part of one.
	const months = $derived.by(() => {
		const out: { key: string; label: string; expenses: Expense[]; totals: Map<string, number>; partial: boolean }[] = [];
		for (const e of expenses) {
			const key = byTime ? monthKey(e.issued_at) : 'all';
			let m = out.at(-1);
			if (!m || m.key !== key) {
				m = { key, label: byTime ? monthLabel(e.issued_at) : '', expenses: [], totals: new Map(), partial: false };
				out.push(m);
			}

			m.expenses.push(e);
			m.totals.set(e.currency, (m.totals.get(e.currency) ?? 0) + e.total);
		}

		if (out.length && offset > 0) out[0].partial = true;
		if (out.length && offset + expenses.length < total) out[out.length - 1].partial = true;

		return out;
	});

	// A month's total in the user's currency (main, null when nothing could
	// be converted); amounts without a rate follow in their own currency.
	function monthTotal(totals: Map<string, number>): {
		main: { amount: number; currency: string; converted: boolean } | null;
		rest: string[];
	} {
		const target = viewCurrency();
		let sum = 0;
		let converted = false;
		const rest: string[] = [];
		for (const [cur, t] of totals) {
			const v = convert(rates.list, t, cur, target);
			if (v === null) rest.push(money(t, cur));
			else {
				sum += v;
				converted ||= cur !== target;
			}
		}

		return { main: rest.length < totals.size ? { amount: sum, currency: target, converted } : null, rest };
	}

	const shared = $derived((session.household?.members.length ?? 0) > 1);
</script>

<svelte:head><title>Troškovi · Sitniš</title></svelte:head>

<ExpensesHeader view="expenses">
	{#snippet extra()}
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
		{#if active}
			<EmptyState title="Nema računa za ove filtere">Probajte šire filtere.</EmptyState>
		{:else}
			<EmptyState title="Još nema troškova">
				Skenirajte QR kod sa fiskalnog računa ili <a href="/expenses/new">dodajte trošak ručno</a>.
			</EmptyState>
		{/if}
	</div>
{:else}
	{#if active}
		<p class="small muted count">
			{count(total, 'račun', 'računa', 'računa')}
			{#if loading}<span class="spinner"></span>{/if}
		</p>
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
							title={m.totals.size > 1 || !m.totals.has(viewCurrency())
								? '* Iznosi u stranim valutama preračunati su po srednjem kursu NBS.'
								: undefined}
						>
							{#if t.main}<BigMoney amount={t.main.amount} currency={t.main.currency} suffix={t.main.converted ? ' *' : ''} />{/if}{#if t.rest.length}{t.main ? ' · ' : ''}{t.rest.join(' · ')}{/if}
						</span>
					{/if}
				</div>
				<ul class="list card flush">
					{#each m.expenses as e (e.id)}
						<li><ExpenseRow expense={e} {shared} /></li>
					{/each}
				</ul>
			</section>
		{/each}

		{#if pages > 1}
			<nav class="row pager" aria-label="Strane">
				<button class="btn small" disabled={current <= 1 || loading} onclick={() => go(applied, offset - PAGE)}>← Novije</button>
				<span class="small muted">Strana {current} od {pages}</span>
				<button class="btn small" disabled={current >= pages || loading} onclick={() => go(applied, offset + PAGE)}>Starije →</button>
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

	.count {
		margin: 0 0 var(--space);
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
