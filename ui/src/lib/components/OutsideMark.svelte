<script lang="ts">
	// Under an item line's amount, when people outside the household had
	// part of it: "Ne računa se" for a line that was all theirs (the
	// amount above it struck through by its parent's .theirs), else what of
	// it was yours and counts ("2 od 6 · 1.480"). Nothing otherwise.
	import HandCoins from '@lucide/svelte/icons/hand-coins';
	import Wallet from '@lucide/svelte/icons/wallet';
	import { money } from '#lib/format.ts';
	import { ownLine } from '#lib/outside.ts';
	import type { Item } from '#lib/types.ts';

	let { item, currency, whole = false }: { item: Pick<Item, 'quantity_milli' | 'total' | 'outside_quantity_milli' | 'outside_total'>; currency: string; whole?: boolean } =
		$props();

	const mine = $derived(ownLine(item));
	// "2 od 6" for pieces; a whole bill without items, or weighed goods, say only what counts.
	const pieces = $derived(!whole && item.quantity_milli % 1000 === 0 && (item.outside_quantity_milli ?? 0) % 1000 === 0);
</script>

{#if item.outside_total}
	{#if mine === 0}
		<span class="mark none" title="Platili drugi, ne ulazi u potrošnju ni budžet"><HandCoins size={13} aria-hidden="true" /> Ne računa se</span>
	{:else}
		<span class="mark own" title="Vaš deo, koji ulazi u potrošnju i budžet; ostatak su platili drugi"
			><Wallet size={13} aria-hidden="true" />
			{#if pieces}{(item.quantity_milli - (item.outside_quantity_milli ?? 0)) / 1000} od {item.quantity_milli / 1000} ·{:else}u budžet{/if}
			{money(mine, currency)}</span
		>
	{/if}
{/if}

<style>
	.mark {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		font-size: 0.75rem;
		font-weight: 500;
		white-space: nowrap;
	}

	.none {
		padding: 2px 8px;
		border-radius: 999px;
		background: color-mix(in srgb, var(--muted) 14%, transparent);
		color: var(--muted);
	}

	.own {
		color: var(--accent);
	}
</style>
