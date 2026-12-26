<script lang="ts">
	// What the household paid for an item's product over time: the latest,
	// lowest and highest unit price, a line of them, and every purchase with
	// its change from the one before. Opened from an item's name.
	import TrendingDown from '@lucide/svelte/icons/trending-down';
	import TrendingUp from '@lucide/svelte/icons/trending-up';
	import { get } from '#lib/api.ts';
	import BarChart from '#lib/components/BarChart.svelte';
	import Sheet from '#lib/components/Sheet.svelte';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { count, date, money, quantity } from '#lib/format.ts';
	import { memberName } from '#lib/members.ts';
	import { message } from '#lib/messages.ts';
	import { changeText, priceChange, summarize, type PriceHistory } from '#lib/prices.ts';
	import { session } from '#lib/session.svelte.ts';

	interface Props {
		/** The item whose product to show; null keeps it closed. */
		item: { id: string; name: string } | null;
		onclose: () => void;
	}

	let { item, onclose }: Props = $props();

	let history = $state<PriceHistory | null>(null);
	let error = $state('');
	let closeButton = $state<HTMLButtonElement>();

	$effect(() => {
		const id = item?.id;
		history = null;
		error = '';
		if (!id) return;

		let cancelled = false;
		get<PriceHistory>(`/items/${id}/prices`)
			.then(({ data }) => {
				if (!cancelled) history = data;
			})
			.catch((err) => {
				if (!cancelled) error = message(err);
			});

		return () => (cancelled = true);
	});

	const shared = $derived((session.household?.members.length ?? 0) > 1);
	const currency = $derived(history?.item.currency ?? 'RSD');
	const summary = $derived(history ? summarize(history.purchases, currency) : null);
	const short = new Intl.DateTimeFormat('sr-Latn-RS', { day: 'numeric', month: 'numeric' });
	// Oldest first, in the item's currency.
	const bars = $derived(
		(history?.purchases ?? [])
			.filter((p) => p.currency === currency)
			.slice(0, 36)
			.reverse()
			.map((p) => ({
				label: short.format(new Date(p.issued_at)),
				title: `${date(p.issued_at)} · ${p.merchant.name}`,
				value: p.unit_price,
				text: money(p.unit_price, p.currency)
			}))
	);
</script>

<Sheet open={item !== null} {onclose} onopen={() => closeButton?.focus()} labelledby="prices-title" width={600} fit glow>
	<header>
		<h2 id="prices-title">Cena kroz vreme</h2>
		<p class="product">{item?.name}</p>
	</header>

	{#if error}
		<div class="alert" role="alert">{error}</div>
	{:else if !history}
		<Skeleton variant="lines" />
	{:else if summary}
		<div class="facts">
			<div class="fact">
				<span class="small muted">Poslednja</span>
				<span class="num value">{money(summary.latest.unit_price, currency)}</span>
				<span class="small muted">{date(summary.latest.issued_at)}</span>
			</div>
			<div class="fact">
				<span class="small muted">Najniža</span>
				<span class="num value">{money(summary.lowest.unit_price, currency)}</span>
				<span class="small muted where">{summary.lowest.merchant.name}</span>
			</div>
			<div class="fact">
				<span class="small muted">Najviša</span>
				<span class="num value">{money(summary.highest.unit_price, currency)}</span>
				<span class="small muted where">{summary.highest.merchant.name}</span>
			</div>
		</div>

		{#if summary.overall !== null}
			<p class="small overall">
				{#if summary.overall > 0}<TrendingUp size={16} aria-hidden="true" />{:else if summary.overall < 0}<TrendingDown
						size={16}
						aria-hidden="true"
					/>{/if}
				Od prve kupovine
				<span class:up={summary.overall > 0} class:down={summary.overall < 0}>{changeText(summary.overall)}</span>
				· {count(summary.count, 'kupovina', 'kupovine', 'kupovina')}
			</p>
		{/if}

		{#if bars.length > 1}
			<BarChart {bars} caption="Jedinična cena po kupovini" line />
		{:else}
			<p class="small muted">Za sada je ovo jedina kupovina ovog proizvoda; cene se upoređuju od sledeće.</p>
		{/if}

		<ul class="purchases sheet-scroll">
			{#each history.purchases as p (p.item_id)}
				{@const delta = priceChange(p.unit_price, p.previous_unit_price)}
				<li class:this={p.expense_id === history.item.expense_id}>
					<div class="what">
						<a href={`/expenses/${p.expense_id}`} onclick={onclose}>{p.merchant.name || 'Račun'}</a>
						<div class="small muted">
							<span class="nowrap">{date(p.issued_at)}</span>
							<span class="nowrap">· {quantity(p.quantity_milli)} × {money(p.unit_price, p.currency)}</span>
							{#if shared}<span class="nowrap">· {memberName(session.household, p.owner_id)}</span>{/if}
							{#if p.expense_id === history.item.expense_id}<span class="nowrap">· ovaj račun</span>{/if}
						</div>
					</div>
					<div class="price">
						<span class="num">{money(p.unit_price, p.currency)}</span>
						{#if delta !== null}
							<span class="small num" class:up={delta > 0} class:down={delta < 0} class:muted={delta === 0}>{changeText(delta)}</span>
						{/if}
					</div>
				</li>
			{/each}
		</ul>

		<p class="small muted basis">
			{#if history.by_barcode}
				Upoređeno po bar-kodu, u svim prodavnicama, i po nazivu sa računa. Cena je po komadu, a merene robe po kilogramu ili
				litru.
			{:else}
				Upoređeno po nazivu sa računa; ista roba pod drugim nazivom, u drugoj prodavnici, se ovde ne vidi. Cena je po komadu, a
				merene robe po kilogramu ili litru.
			{/if}
		</p>
	{:else}
		<p class="muted">Ova stavka je popust, pa nema cenu za poređenje.</p>
	{/if}

	<div class="actions">
		<button type="button" class="btn" bind:this={closeButton} onclick={onclose}>Zatvori</button>
	</div>
</Sheet>

<style>
	header {
		display: grid;
		gap: 4px;
	}

	h2 {
		margin: 0;
	}

	.product {
		margin: 0;
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.facts {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 10px;
		margin-top: 8px;
	}

	.fact {
		display: grid;
		gap: 2px;
		padding: 12px 14px;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: color-mix(in srgb, var(--accent) 4%, var(--surface));
	}

	.value {
		font-size: 1.05rem;
		font-weight: 600;
	}

	.where {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.overall {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 6px;
		margin: 4px 0 0;
	}

	.up {
		color: var(--danger);
		font-weight: 600;
	}

	.down {
		color: var(--accent);
		font-weight: 600;
	}

	.purchases {
		list-style: none;
		margin: 4px 0 0;
		padding: 0;
		border-top: 1px solid var(--border);
	}

	.purchases li {
		display: grid;
		grid-template-columns: 1fr auto;
		gap: 12px;
		align-items: center;
		padding: 12px 10px;
		border-bottom: 1px solid var(--border);
	}

	.purchases li.this {
		background: color-mix(in srgb, var(--accent) 7%, transparent);
		border-radius: var(--radius-sm);
	}

	.what {
		min-width: 0;
	}

	.what a {
		font-weight: 500;
		text-decoration: none;
		overflow-wrap: anywhere;
	}

	.what a:hover {
		text-decoration: underline;
	}

	.price {
		display: grid;
		justify-items: end;
		gap: 2px;
	}

	.price .num:first-child {
		font-weight: 600;
	}

	.nowrap {
		white-space: nowrap;
	}

	.basis {
		margin: 4px 0 0;
	}

	.actions {
		display: flex;
		justify-content: flex-end;
		margin-top: 6px;
	}

	@media (max-width: 560px) {
		.facts {
			gap: 8px;
		}

		.fact {
			padding: 10px;
		}

		.value {
			font-size: 0.95rem;
		}

		.actions .btn {
			flex: 1;
			min-height: 46px;
		}
	}
</style>
