<script lang="ts">
	// Računi's and Stavke's one-tap "Obeleženi" filter: only the expenses
	// you bookmarked (and their items), together with the other filters.
	// O switches it too (elsewhere, +layout.svelte opens Troškovi with it).
	import Star from '@lucide/svelte/icons/star';
	import type { Filters } from '#lib/filters.ts';
	import { matches, skip, titled } from '#lib/shortcuts.ts';

	let { applied, onchange }: { applied: Filters; onchange: (f: Filters) => void } = $props();

	const on = $derived(applied.bookmarked === '1');
	const toggle = () => onchange({ ...applied, bookmarked: on ? '' : '1' });

	function shortcut(e: KeyboardEvent) {
		if (skip(e) || !matches(e, 'bookmarked')) return;
		e.preventDefault();
		toggle();
	}
</script>

<svelte:window onkeydown={shortcut} />

<button
	class="btn small iconic"
	class:on
	aria-pressed={on}
	title={titled(on ? 'Prikaži sve' : 'Samo troškovi koje ste obeležili', 'bookmarked')}
	onclick={toggle}
>
	{#if on}<Star size={16} fill="currentColor" aria-hidden="true" />{:else}<Star size={16} aria-hidden="true" />{/if}
	Obeleženi
</button>

<style>
	.on {
		color: var(--star);
		border-color: color-mix(in srgb, var(--star) 50%, transparent);
		background: color-mix(in srgb, var(--star) 10%, transparent);
	}
</style>
