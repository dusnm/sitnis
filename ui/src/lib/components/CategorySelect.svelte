<script lang="ts">
	import { categories, colorOf } from '#lib/categories.svelte.ts';
	import type { CategorySource } from '#lib/types.ts';

	let {
		value,
		source,
		onchange,
		disabled = false,
		label = 'Kategorija'
	}: {
		value?: string;
		source?: CategorySource;
		onchange: (categoryID: string) => void;
		disabled?: boolean;
		label?: string;
	} = $props();

	const automatic = $derived(value && (source === 'price_list' || source === 'shop'));
	// Set automatically from the household's earlier choices.
	const learned = $derived(value && source === 'learned');
</script>

<div class="cat">
	<span class="dot" aria-hidden="true" style:background={colorOf(value)}></span>
	<select
		aria-label={label}
		value={value ?? ''}
		{disabled}
		onchange={(e) => onchange((e.currentTarget as HTMLSelectElement).value)}
	>
		<option value="">Bez kategorije</option>
		{#each categories.list as c (c.id)}
			<option value={c.id}>{c.name}</option>
		{/each}
	</select>
	{#if learned}
		<span class="badge auto" title="Prema vašim ranijim izborima za ovaj proizvod">naučeno</span>
	{:else if automatic}
		<span class="badge auto" title={source === 'shop' ? 'Prema delatnosti prodavnice' : 'Prema cenovnicima trgovina'}>
			automatski
		</span>
	{/if}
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

	select {
		min-height: 34px;
		padding: 4px 30px 4px 8px;
		font-size: 0.9rem;
		max-width: 260px;
	}
</style>
