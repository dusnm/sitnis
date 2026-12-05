<script lang="ts">
	// An amount in the user's currency. One in another currency is shown
	// converted at today's NBS middle rate, with a chip that switches to
	// the original amount and back.
	import { date, money } from '#lib/format.ts';
	import { profile } from '#lib/profile.svelte.ts';
	import { convert, displayCurrency, rates } from '#lib/rates.svelte.ts';

	let { amount, currency }: { amount: number; currency: string } = $props();

	const target = $derived(displayCurrency(rates.list, profile.data?.currency));
	const converted = $derived(currency === target ? amount : convert(rates.list, amount, currency, target));
	let original = $state(false);

	const label = $derived(
		original
			? `Originalni iznos. Prikaži preračunato u ${target}`
			: `Preračunato po srednjem kursu NBS${rates.list ? ` od ${date(rates.list.list_date)}` : ''} – prikaži originalni iznos u ${currency}`
	);
</script>

{#if currency === target || converted === null}
	<span class="money">{money(amount, currency)}</span>
{:else}
	<span class="money converted">
		{original ? money(amount, currency) : money(converted, target)}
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
			{currency} ⇄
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
