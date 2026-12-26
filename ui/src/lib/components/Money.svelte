<script lang="ts">
	// An amount in the user's currency. One in another currency is shown
	// converted, its currency a button that switches to the original amount
	// and back:
	// its dinar value at the NBS middle rate of its day (on: when it was
	// spent or falls due; today's for one still to come, or without on),
	// shown in a currency other than dinars at today's rate. Until its day's
	// list loads, it shows the original amount.
	import { date, dayKey, money, moneyParts } from '#lib/format.ts';
	import { convertOn, listOn, rates, today } from '#lib/rates.svelte.ts';
	import { viewCurrency } from '#lib/view.svelte.ts';


	// big: a total, with the currency smaller beside it (as BigMoney).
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
	<!-- The currency in a quiet grey pill, the shape of a converted
	     amount's switch below without its color. -->
	{@const p = moneyParts(amount, currency)}
	{#snippet code()}<span class="unit plain">{p.currency}</span>{/snippet}
	<span class="money" class:big class:before={p.before} aria-label={money(amount, currency)}
		><span aria-hidden="true"
			>{#if p.before}{@render code()}{/if}<span class="n">{p.number}</span>{#if !p.before}{@render code()}{/if}</span
		></span
	>
{:else}
	<!-- The currency is the switch between the converted amount and the
	     original: a soft pill, so it reads as one. -->
	{@const p = original ? moneyParts(amount, currency) : moneyParts(converted, target)}
	{#snippet unit()}
		<button
			type="button"
			class="unit"
			class:on={original}
			title={label}
			aria-label={label}
			aria-pressed={original}
			onclick={(e) => {
				// Inside links (e.g. list rows): switch, don't navigate.
				e.preventDefault();
				e.stopPropagation();
				original = !original;
			}}>{p.currency}</button
		>
	{/snippet}
	<span class="money converted" class:big class:before={p.before}
		>{#if p.before}{@render unit()}{/if}<span class="n">{p.number}</span>{#if !p.before}{@render unit()}{/if}</span
	>
{/if}

<style>
	.money {
		white-space: nowrap;
	}

	/* The currency as a soft pill, so it reads as something to tap
	   without a separate control; outlined while the original shows. */
	.unit {
		margin-left: 0.35em;
		padding: 0 0.4em;
		border: 0;
		border-radius: 6px;
		background: color-mix(in srgb, var(--accent) 14%, transparent);
		box-shadow: inset 0 0 0 1px transparent;
		color: var(--accent-strong);
		font: inherit;
		line-height: 1.35;
		cursor: pointer;
		transition:
			background 0.15s,
			box-shadow 0.15s;
	}

	.before .unit {
		margin: 0 0.35em 0 0;
	}

	button.unit:hover {
		background: color-mix(in srgb, var(--accent) 24%, transparent);
	}

	.unit.on {
		box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 70%, transparent);
	}

	/* Not a switch: grey, and nothing on hover. */
	.unit.plain {
		display: inline-block;
		background: color-mix(in srgb, var(--text) 8%, transparent);
		color: var(--muted);
		cursor: auto;
	}

	.unit:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}

	/* A big total's currency: smaller beside it and no pill, as
	   BigMoney's; muted, or the accent where it's the switch. */
	.big .unit {
		margin-left: 0.3em;
		padding: 0;
		border-radius: 3px;
		background: none;
		box-shadow: none;
		font-family: var(--font);
		font-size: 0.55em;
		font-weight: 600;
		letter-spacing: 0;
	}

	.big.before .unit {
		margin: 0 0.3em 0 0;
	}

	.big .unit.plain {
		color: var(--muted);
	}

	.big button.unit:hover,
	.big .unit.on {
		background: none;
		color: var(--accent-strong);
	}

	/* The original amount: underlined, so it's plain which one shows. */
	.big .unit.on {
		box-shadow: none;
		text-decoration: underline;
		text-underline-offset: 3px;
	}
</style>
