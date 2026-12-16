<script lang="ts">
	import ArrowLeftRight from '@lucide/svelte/icons/arrow-left-right';
	// An amount in the user's currency. One in another currency is shown
	// converted, with a chip that switches to the original amount and back:
	// its dinar value at the NBS middle rate of its day (on: when it was
	// spent or falls due; today's for one still to come, or without on),
	// shown in a currency other than dinars at today's rate. Until its day's
	// list loads, it shows the original amount.
	import { date, dayKey, money } from '#lib/format.ts';
	import { convertOn, listOn, rates, today } from '#lib/rates.svelte.ts';
	import { viewCurrency } from '#lib/view.svelte.ts';

	import BigMoney from './BigMoney.svelte';

	// big: a total, with the currency smaller (BigMoney).
	let {
		amount,
		currency,
		on,
		big = false
	}: { amount: number; currency: string; on?: string; big?: boolean } = $props();

	const target = $derived(viewCurrency());
	// The dinar value's list (none for dinars), and today's to show it in
	// another currency.
	const list = $derived(currency === target || currency === 'RSD' ? null : listOn(on));
	const todayList = $derived(target === 'RSD' ? null : rates.list);
	const converted = $derived(
		currency === target ? amount : list === undefined ? null : convertOn(list, todayList, amount, currency, target)
	);
	const upcoming = $derived(!on || dayKey(on) >= today());
	let original = $state(false);

	const od = (l: typeof list) => (l ? ` od ${date(l.list_date)}` : '');
	const how = $derived(
		list && !upcoming
			? target === 'RSD'
				? `Preračunato po srednjem kursu NBS${od(list)}, na dan troška`
				: `Preračunato u dinare po srednjem kursu NBS${od(list)}, na dan troška, a u ${target} po današnjem${od(todayList)}`
			: `Preračunato po današnjem srednjem kursu NBS${od(todayList ?? list)}`
	);
	const label = $derived(
		original ? `Originalni iznos. Prikaži preračunato u ${target}` : `${how} – prikaži originalni iznos u ${currency}`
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
