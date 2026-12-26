<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import Picker from './Picker.svelte';
	import { categories, categoryOptions, colorOf } from '#lib/categories.svelte.ts';
	import type { CategorySource } from '#lib/types.ts';

	let {
		value,
		source,
		onchange,
		disabled = false,
		label = 'Kategorija',
		subtitle,
		listed = false
	}: {
		value?: string;
		source?: CategorySource;
		onchange: (categoryID: string) => void;
		disabled?: boolean;
		label?: string;
		/** What it's the category of, under the phone sheet's heading. */
		subtitle?: string;
		/**
		 * In a list of items: the dot, the dropdown and a badge (one on every
		 * row, "ručno" or "nerazvrstano" where nothing set it automatically)
		 * become cells of the list's grid, so they line up from row to row.
		 * On a phone they stay together on a line of their own.
		 */
		listed?: boolean;
	} = $props();

	const automatic = $derived(value && (source === 'price_list' || source === 'shop'));
	// Set automatically from the household's earlier choices.
	const learned = $derived(value && source === 'learned');
	const name = $derived(categories.list.find((c) => c.id === value)?.name ?? 'Bez kategorije');
</script>

<div class="cat" class:listed class:off={disabled} style:--pill={colorOf(value)}>
	<span class="dot" aria-hidden="true" style:background={colorOf(value)}></span>
	<Picker {label} title={label} {subtitle} value={value ?? ''} options={categoryOptions()} searchable {disabled} {onchange} />
	{#if listed}<span class="pilltext" aria-hidden="true">{name}</span>{/if}
	{#if learned}
		<span class="badge auto" title="Prema vašim ranijim izborima za ovaj proizvod">naučeno</span>
	{:else if automatic}
		<span class="badge auto" title={source === 'shop' ? 'Prema delatnosti prodavnice' : 'Prema cenovnicima trgovina'}
			><span class:roomy-only={listed}>automatski</span>{#if listed}<span class="narrow-only">auto</span>{/if}</span
		>
	{:else if listed && value}
		<span class="badge" title="Kategoriju je izabrao član domaćinstva">ručno</span>
	{:else if listed}
		<!-- On a phone the pill's "Bez kategorije" says it. -->
		<span class="badge roomy-only" title="Stavka još nema kategoriju">nerazvrstano</span>
	{/if}
	{#if listed}<ChevronDown class="chev" size={14} aria-hidden="true" />{/if}
</div>

<style>
	.cat {
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
	}

	.dot {
		flex: none;
		width: 10px;
		height: 10px;
		border-radius: 50%;
	}

	.cat :global(.pk) {
		min-height: 34px;
		padding: 4px 30px 4px 8px;
		font-size: 0.9rem;
		max-width: 260px;
	}

	.listed {
		display: contents;
	}

	/* All as wide as the longest choice in the list, so the column reads
	   as one. */
	.listed :global(.pk) {
		width: 100%;
		max-width: 240px;
	}

	.listed .badge {
		/* Centred in its column: the same room before and after, whatever its word. */
		justify-self: center;
	}

	/* In a narrow list (see the rows container), a listed one is a pill: the dot, the name and where it
	   came from, tinted in its color. The picker's control lies invisibly
	   over it, so a tap anywhere on it opens the list. */
	.pilltext,
	.cat :global(.chev) {
		display: none;
	}

	@container rows (max-width: 760px) {
		.listed {
			position: relative;
			display: inline-flex;
			gap: 6px;
			max-width: 100%;
			padding: 6px 10px;
			border: 1px solid color-mix(in srgb, var(--pill) 30%, var(--border));
			border-radius: 999px;
			background: color-mix(in srgb, var(--pill) 12%, transparent);
			font-size: 0.85rem;
		}

		.listed :global(.pk) {
			position: absolute;
			inset: 0;
			width: 100%;
			max-width: none;
			min-height: 0;
			opacity: 0;
			cursor: pointer;
		}

		.listed .dot {
			width: 8px;
			height: 8px;
		}

		.listed .pilltext {
			display: block;
			min-width: 0;
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
		}

		.listed .badge {
			padding: 0;
			background: none;
			color: var(--muted);
			font-weight: 500;
		}

		.listed :global(.chev) {
			display: block;
			flex: none;
			color: var(--muted);
		}

		.listed:focus-within {
			outline: 2px solid var(--accent);
			outline-offset: 2px;
		}

		.listed.off {
			opacity: 0.6;
		}
	}
</style>
