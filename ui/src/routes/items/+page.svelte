<script lang="ts">
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get, put } from '#lib/api.ts';
	import { categories } from '#lib/categories.svelte.ts';
	import CategorySelect from '#lib/components/CategorySelect.svelte';
	import GroupSelect from '#lib/components/GroupSelect.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ExpensesHeader from '#lib/components/ExpensesHeader.svelte';
	import ExportButton from '#lib/components/ExportButton.svelte';
	import FilterPanel from '#lib/components/FilterPanel.svelte';
	import BookmarkedToggle from '#lib/components/BookmarkedToggle.svelte';
	import ListTotal from '#lib/components/ListTotal.svelte';
	import PriceButton from '#lib/components/PriceButton.svelte';
	import PriceHistoryDialog from '#lib/components/PriceHistoryDialog.svelte';
	import Money from '#lib/components/Money.svelte';
	import OutsideMark from '#lib/components/OutsideMark.svelte';
	import { ownLine } from '#lib/outside.ts';
	import { activeCount, filterQuery, filterSearch, readFilters, type Filters } from '#lib/filters.ts';
	import { count, date } from '#lib/format.ts';
	import { quantityText, splitName } from '#lib/itemName.ts';
	import { memberName } from '#lib/members.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { ItemDetails, PageMeta } from '#lib/types.ts';

	const PAGE = 20;
	// "16. dec": dates on a phone's one-line row.
	const shortDay = new Intl.DateTimeFormat('sr-Latn-RS', { day: 'numeric', month: 'short' });
	const shortDate = (iso: string) => shortDay.format(new Date(iso));

	const applied = $derived(readFilters(page.url.searchParams));
	const offset = $derived(Math.max(0, Number(page.url.searchParams.get('offset')) || 0));

	let items = $state<ItemDetails[]>([]);
	let meta = $state<PageMeta | null>(null);
	let loading = $state(true);
	let error = $state('');
	let saving = $state<string | null>(null);
	let showFilters = $state(false);
	// The item whose price history is open.
	let prices = $state<{ id: string; name: string } | null>(null);

	$effect(() => {
		const f = applied;
		const off = offset;
		loading = true;
		error = '';

		const query = { ...filterQuery(f), limit: PAGE, offset: off || undefined };

		let cancelled = false;
		get<ItemDetails[]>('/items', { query })
			.then(({ data, meta: m }) => {
				if (cancelled) return;
				items = data;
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

	async function setCategory(it: ItemDetails, categoryID: string) {
		saving = it.id;
		try {
			await put(`/items/${it.id}/category`, { category_id: categoryID || null });
			it.category_id = categoryID || undefined;
			it.category_name = categories.list.find((c) => c.id === categoryID)?.name;
			it.category_source = 'user';
		} catch (err) {
			error = message(err);
		} finally {
			saving = null;
		}
	}

	// A receipt without items is one row; its group is the receipt's.
	async function setGroup(it: ItemDetails, groupID: string) {
		saving = it.expense_id;
		try {
			await put(`/expenses/${it.expense_id}/group`, { category_group_id: groupID || null });
			it.category_group_id = groupID || undefined;
			it.category_group_name = categories.groups.find((g) => g.id === groupID)?.name;
		} catch (err) {
			error = message(err);
		} finally {
			saving = null;
		}
	}

	const shared = $derived((session.household?.members.length ?? 0) > 1);
	const total = $derived(meta?.total ?? 0);
	const pages = $derived(Math.max(1, Math.ceil(total / PAGE)));
	const current = $derived(Math.floor(offset / PAGE) + 1);
</script>

<svelte:head><title>Stavke · Troškovi · Sitniš</title></svelte:head>

<ExpensesHeader view="items">
	{#snippet extra()}
		<BookmarkedToggle {applied} onchange={(f) => go(f)} />
		<button class="btn small filters-toggle" onclick={() => (showFilters = !showFilters)} aria-expanded={showFilters}>
			Filteri{#if active}&nbsp;<span class="badge">{active}</span>{/if}
		</button>
		<ExportButton {applied} onerror={(m) => (error = m)} />
	{/snippet}
</ExpensesHeader>

<FilterPanel view="items" {applied} open={showFilters} onapply={(f) => go(f)} />

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if loading && !items.length}
	<Skeleton count={6} />
{:else if !items.length && !error}
	<div class="card">
		{#if applied.bookmarked && active === 1}
			<EmptyState title="Još nema obeleženih računa">
				Otvorite račun i izaberite <strong>Obeleži</strong>; ovde se onda vide njegove stavke.
			</EmptyState>
		{:else}
			<EmptyState title={active ? 'Nema stavki za ove filtere' : 'Još nema stavki'}>
				{#if active}Probajte šire filtere.{:else}Stavke se pojavljuju kada skenirate račun.{/if}
			</EmptyState>
		{/if}
	</div>
{:else}
	{#if active}
		<ListTotal label={count(total, 'stavka', 'stavke', 'stavki')} sums={meta?.sums ?? []} member={applied.owner} {loading} />
	{:else}
		<p class="small muted count">
			{count(total, 'stavka', 'stavke', 'stavki')}
			{#if loading}<span class="spinner"></span>{/if}
		</p>
	{/if}
	<ul class="list card flush items" class:dim={loading}>
		{#each items as it (it.id || it.expense_id)}
			{@const n = splitName(it.name)}
			<li class="item">
				<div class="what">
					{#if it.missing_items}
						<div class="name missing">Stavke nedostaju</div>
					{:else}
						<div class="name">{n.name}<span class="roomy-only">{n.code}</span></div>
					{/if}
					<div class="small muted meta">
						<a href={`/expenses/${it.expense_id}`}>{it.merchant.name || 'Račun'}</a>
						<span class="nowrap">· <span class="roomy-only">{date(it.issued_at)}</span><span class="narrow-only">{shortDate(it.issued_at)}</span></span>
						{#if !it.missing_items}<span class="nowrap">· {quantityText(it.quantity_milli, it.total, it.currency, n.unit)}</span>{/if}
						{#if shared}<span class="nowrap"
								>· <span class="roomy-only">{memberName(session.household, it.owner_id)}</span><span class="narrow-only"
									>{memberName(session.household, it.owner_id).split(' ')[0]}</span
								></span
							>{/if}
					</div>
				</div>
				{#if it.missing_items}
					<GroupSelect listed subtitle={it.merchant.name || undefined} value={it.category_group_id} badge disabled={saving === it.expense_id} onchange={(g) => setGroup(it, g)} />
				{:else}
					<CategorySelect
						listed
						subtitle={n.name}
						value={it.category_id}
						source={it.category_source}
						disabled={saving === it.id}
						onchange={(c) => setCategory(it, c)}
					/>
				{/if}
				<div class="num amount" class:theirs={!!it.outside_total && ownLine(it) === 0}>
					<span class="paper"><Money amount={it.total} currency={it.currency} on={it.issued_at} /></span>
					<OutsideMark item={it} currency={it.currency} whole={it.missing_items} />
					{#if it.portion !== undefined && it.portion !== ownLine(it)}
						<div class="small muted part" title="Deo raspodeljenog računa">deo <Money amount={it.portion} currency={it.currency} on={it.issued_at} /></div>
					{/if}
				</div>
				<PriceButton
					name={it.name}
					disabled={it.missing_items || it.total <= 0}
					onclick={() => (prices = { id: it.id, name: it.name })}
				/>
			</li>
		{/each}
	</ul>

	{#if pages > 1}
		<nav class="row pager" aria-label="Strane">
			<button class="btn small" disabled={current <= 1 || loading} onclick={() => go(applied, offset - PAGE)}><ChevronLeft size={16} aria-hidden="true" /> Prethodna</button>
			<span class="small muted">Strana {current} od {pages}</span>
			<button class="btn small" disabled={current >= pages || loading} onclick={() => go(applied, offset + PAGE)}>Sledeća <ChevronRight size={16} aria-hidden="true" /></button>
		</nav>
	{/if}
{/if}

<PriceHistoryDialog item={prices} onclose={() => (prices = null)} />

<style>
	.filters-toggle {
		display: none;
	}

	.count {
		margin: 0 0 var(--space);
	}

	.flush {
		padding: 0;
	}

	.dim {
		opacity: 0.6;
	}

	/* One grid for the whole list, its rows on it (subgrid): name, the
	   category's dot, dropdown and badge, amount and the price history's
	   button line up from row to row. */
	.amount {
		text-align: right;
	}

	.items {
		container: rows / inline-size;
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto auto auto auto auto;
		column-gap: 12px;
	}

	.item {
		display: grid;
		grid-column: 1 / -1;
		grid-template-columns: subgrid;
		row-gap: 8px;
		align-items: center;
		padding: 10px var(--space);
	}

	.what {
		display: grid;
		gap: 2px;
		min-width: 0;
	}

	.name {
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.missing {
		font-style: italic;
		font-weight: 400;
		color: var(--muted);
	}

	.amount {
		font-weight: 600;
		text-align: right;
		min-width: 90px;
	}

	.part {
		font-weight: 400;
		white-space: nowrap;
	}

	/* The paper's amount, and under it what of it counts. */
	.amount {
		display: grid;
		justify-items: end;
		gap: 4px;
	}

	.amount.theirs .paper {
		color: var(--muted);
		font-weight: 400;
		text-decoration: line-through;
	}

	.pager {
		justify-content: center;
		margin-top: 16px;
	}

	@media (max-width: 720px) {
		.filters-toggle {
			display: inline-flex;
			justify-content: center;
		}
	}

	/* When the list is narrow (a phone, or a narrow window beside the
	   menu) its rows rearrange; the list's own width decides, not the
	   window's. */
	@container rows (max-width: 760px) {
		/* Name and amount on top, the category's pill under them with the
		   price history's button at the end of its line. Each row sizes
		   its own columns, so one wide amount doesn't narrow every name. */
		.item {
			grid-template-columns: minmax(0, 1fr) auto;
			column-gap: 12px;
			row-gap: 10px;
			padding: 12px var(--space);
		}

		.what {
			grid-area: 1 / 1;
		}

		.amount {
			grid-area: 1 / 2;
			align-self: start;
			text-align: right;
		}


		/* The pill may run under the amount, up to the price button. */
		.item :global(.cat),
		.item :global(.group) {
			grid-row: 2;
			grid-column: 1 / -1;
			justify-self: start;
			max-width: calc(100% - 48px);
		}

		.item :global(.pricebtn) {
			grid-area: 2 / 2;
		}

		/* Shop, date, quantity and member on one line under the name
		   and the amount, across the row; a long shop name gives way. */
		.what {
			display: contents;
		}

		.name {
			grid-area: 1 / 1;
		}

		.meta {
			grid-row: 2;
			grid-column: 1 / -1;
			display: flex;
			gap: 0.3em;
			min-width: 0;
			margin-top: -6px;
			overflow: hidden;
			white-space: nowrap;
		}

		.meta > * {
			flex: none;
		}

		.meta > a {
			flex: 0 1 auto;
			min-width: 3em;
			overflow: hidden;
			text-overflow: ellipsis;
		}

		.item :global(.cat),
		.item :global(.group),
		.item :global(.pricebtn) {
			grid-row: 3;
		}
	}
</style>
