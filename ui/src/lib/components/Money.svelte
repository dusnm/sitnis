<script lang="ts">
	import ArrowLeftRight from '@lucide/svelte/icons/arrow-left-right';
	// An amount in the user's currency. One in another currency is shown
	// converted at today's NBS middle rate, with a chip that switches to
	// the original amount and back.
	import { date, money } from '#lib/format.ts';
	import { convert, rates } from '#lib/rates.svelte.ts';
	import { viewCurrency } from '#lib/view.svelte.ts';

	import BigMoney from './BigMoney.svelte';

	// big: a total, with the currency smaller (BigMoney).
	let { amount, currency, big = false }: { amount: number; currency: string; big?: boolean } = $props();

	const target = $derived(viewCurrency());
	const converted = $derived(currency === target ? amount : convert(rates.list, amount, currency, target));
	let original = $state(false);

	const label = $derived(
		original
			? `Originalni iznos. Prikaži preračunato u ${target}`
			: `Preračunato po srednjem kursu NBS${rates.list ? ` od ${date(rates.list.list_date)}` : ''} – prikaži originalni iznos u ${currency}`
	);
</script>

{#if currency === target || converted === null}
	<span class="money">{#if big}<BigMoney {amount} {currency} />{:else}{money(amount, currency)}{/if}</span>
{:else}
	<span class="money converted">
		{#if big}
			<BigMoney amount={original ? amount : converted} currency={original ? currency : target} />
		{:else}
			{original ? money(amount, currency) : money(converted, target)}
		{/if}
		<button
			type="button"
			class="chip"
			class:on={original}
			title={label}
			aria-label={label}
			aria-pressed={original}
			onclick={(e) => {
				// Inside links (e.g. list rows): switch, don't navigate.
				e.preventDefault();
				e.stopPropagation();
				original = !original;
			}}
		>
			{currency} <ArrowLeftRight size={12} aria-hidden="true" />
		</button>
	</span>
{/if}

<style>
	.money {
		white-space: nowrap;
	}

	.converted {
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}

	.chip {
		display: inline-flex;
		align-items: center;
		gap: 3px;
		padding: 1px 6px;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--surface-2);
		color: var(--muted);
		font: inherit;
		font-size: 0.7rem;
		font-weight: 600;
		line-height: 1.5;
		cursor: pointer;
	}

	.chip:hover {
		color: var(--text);
	}

	.chip.on {
		border-color: var(--accent);
		background: var(--accent-soft);
		color: var(--accent-strong);
	}
</style>
