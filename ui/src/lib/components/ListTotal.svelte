<script lang="ts">
	// Above a filtered list (Računi, Stavke): how many match and their total
	// over every page, in the user's currency; on Računi filtered by items,
	// also the part that's those items; filtered by member, what their parts
	// of split bills come to. Amounts in currencies without a rate follow in
	// their own.
	import BigMoney from '#lib/components/BigMoney.svelte';
	import { money } from '#lib/format.ts';
	import { rates, sumIn, type SumIn } from '#lib/rates.svelte.ts';
	import { memberName } from '#lib/members.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Sum } from '#lib/types.ts';
	import { viewCurrency } from '#lib/view.svelte.ts';

	let {
		label,
		sums,
		loading = false,
		member = ''
	}: { label: string; sums: Sum[]; loading?: boolean; member?: string } = $props();

	const RATE_NOTE = '* Iznosi u stranim valutama preračunati su po srednjem kursu NBS.';

	const total = $derived(sumIn(rates.list, sums.map((s) => [s.currency, s.total]), viewCurrency()));
	const matched = $derived(
		sums.some((s) => s.matched_total !== undefined)
			? sumIn(rates.list, sums.map((s) => [s.currency, s.matched_total ?? 0]), viewCurrency())
			: null
	);
	// The part is worth showing only when it's less than the whole.
	const partial = $derived(!!matched && sums.some((s) => (s.matched_total ?? 0) !== s.total));
	// Filtered by member: their parts, when split bills make them differ.
	const portion = $derived(
		sums.some((s) => s.portion !== undefined && s.portion !== s.total)
			? sumIn(rates.list, sums.map((s) => [s.currency, s.portion ?? s.total]), viewCurrency())
			: null
	);
</script>

{#snippet amount(t: SumIn, big: boolean)}
	{#if t.main}
		{#if big}<BigMoney amount={t.main.amount} currency={t.main.currency} suffix={t.main.converted ? ' *' : ''} />{:else}{money(t.main.amount, t.main.currency)}{t.main.converted ? ' *' : ''}{/if}
	{/if}{#if t.rest.length}{t.main ? ' · ' : ''}{t.rest.join(' · ')}{/if}
{/snippet}

<div class="card total" aria-live="polite">
	<div class="spread">
		<span class="small muted">{label}{#if loading}&nbsp;<span class="spinner"></span>{/if}</span>
		{#if sums.length}
			<span class="num sum" title={total.main?.converted ? RATE_NOTE : undefined}>{@render amount(total, true)}</span>
		{/if}
	</div>
	{#if matched && partial}
		<div class="spread small muted">
			<span>od toga stavke za ove filtere</span>
			<span class="num" title={matched.main?.converted ? RATE_NOTE : undefined}>{@render amount(matched, false)}</span>
		</div>
	{/if}
	{#if portion}
		<div class="spread small muted">
			<span>{member === session.userID ? 'od toga vaš deo' : `od toga deo: ${memberName(session.household, member)}`}</span>
			<span class="num" title={portion.main?.converted ? RATE_NOTE : undefined}>{@render amount(portion, false)}</span>
		</div>
	{/if}
</div>

<style>
	.total {
		display: grid;
		gap: 4px;
		margin-bottom: var(--space);
		padding: 12px 16px;
	}

	.spread {
		align-items: baseline;
		gap: 12px;
	}

	.sum {
		font-size: 1.35rem;
		font-weight: 650;
		text-align: right;
	}
</style>
