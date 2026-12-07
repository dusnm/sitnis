<script lang="ts">
	import { categories, groupColorOf } from '#lib/categories.svelte.ts';

	// The category group of a receipt without items, which counts whole
	// toward it.
	let {
		value,
		onchange,
		disabled = false,
		badge = false,
		label = 'Grupa kategorija'
	}: {
		value?: string;
		onchange: (groupID: string) => void;
		disabled?: boolean;
		/** Marks it as the whole receipt's, among items' categories. */
		badge?: boolean;
		label?: string;
	} = $props();
</script>

<div class="group">
	<span class="dot" aria-hidden="true" style:background={groupColorOf(value)}></span>
	<select
		aria-label={label}
		value={value ?? ''}
		{disabled}
		onchange={(e) => onchange((e.currentTarget as HTMLSelectElement).value)}
	>
		<option value="">Bez grupe</option>
		{#each categories.groups as g (g.id)}
			<option value={g.id}>{g.name}</option>
		{/each}
	</select>
	{#if badge}
		<span class="badge auto" title="Račun bez stavki se ceo računa u grupu">ceo račun</span>
	{/if}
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

	select {
		min-height: 34px;
		padding: 4px 30px 4px 8px;
		font-size: 0.9rem;
		max-width: 260px;
	}
</style>
