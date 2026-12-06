<script lang="ts">
	// A big total: the number at full size, the currency smaller and muted
	// beside it, so the figure reads at a glance. The same text as money().
	import { moneyParts } from '#lib/format.ts';

	let { amount, currency = 'RSD', suffix = '' }: { amount: number; currency?: string; suffix?: string } = $props();

	const p = $derived(moneyParts(amount, currency));
</script>

<span class="big" aria-label={`${p.before ? p.currency + ' ' : ''}${p.number}${p.before ? '' : ' ' + p.currency}${suffix}`}>
	{#if p.before}<span class="cur before" aria-hidden="true">{p.currency}</span>{/if}<span class="n" aria-hidden="true">{p.number}</span>{#if !p.before}<span class="cur" aria-hidden="true">{p.currency}</span>{/if}{#if suffix}<span class="cur" aria-hidden="true">{suffix}</span>{/if}
</span>

<style>
	.big {
		white-space: nowrap;
	}

	.cur {
		margin-left: 0.3em;
		font-family: var(--font);
		font-size: 0.55em;
		font-weight: 600;
		letter-spacing: 0;
		color: var(--muted);
	}

	.cur.before {
		margin-left: 0;
		margin-right: 0.3em;
	}
</style>
