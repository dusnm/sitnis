<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import Picker from './Picker.svelte';
	import { categories, groupColorOf, groupOptions } from '#lib/categories.svelte.ts';

	// The category group of a receipt without items, which counts whole
	// toward it.
	let {
		value,
		onchange,
		disabled = false,
		badge = false,
		label = 'Grupa kategorija',
		subtitle,
		listed = false
	}: {
		value?: string;
		onchange: (groupID: string) => void;
		disabled?: boolean;
		/** Marks it as the whole receipt's, among items' categories. */
		badge?: boolean;
		label?: string;
		/** What it's the group of, under the phone sheet's heading. */
		subtitle?: string;
		/** In a list of items: as CategorySelect's listed. */
		listed?: boolean;
	} = $props();

	const name = $derived(categories.groups.find((g) => g.id === value)?.name ?? 'Bez grupe');
</script>

<div class="group" class:listed class:off={disabled} style:--pill={groupColorOf(value)}>
	<span class="dot" aria-hidden="true" style:background={groupColorOf(value)}></span>
	<Picker {label} title={label} {subtitle} value={value ?? ''} options={groupOptions('Bez grupe')} {disabled} {onchange} />
	{#if listed}<span class="pilltext" aria-hidden="true">{name}</span>{/if}
	{#if badge || listed}
		<span class="badge auto" title="Račun bez stavki se ceo računa u grupu">ceo račun</span>
	{/if}
	{#if listed}<ChevronDown class="chev" size={14} aria-hidden="true" />{/if}
</div>

<style>
	.group {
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

	.group :global(.pk) {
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
	.group :global(.chev) {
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
