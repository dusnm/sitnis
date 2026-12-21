<script lang="ts">
	// Two ways to draw a chart: written out on a computer, icons on a phone.
	import type { Component } from 'svelte';

	interface Kind {
		label: string;
		icon: Component<{ size?: number; 'aria-hidden'?: 'true' }>;
	}

	let { label, first, second, on, set }: { label: string; first: Kind; second: Kind; on: boolean; set: (second: boolean) => void } =
		$props();
</script>

<div class="switch kind" role="group" aria-label={label}>
	{#each [first, second] as k, i (k.label)}
		{@const pressed = on === (i === 1)}
		<button type="button" class:on={pressed} aria-pressed={pressed} aria-label={k.label} onclick={() => set(i === 1)}>
			<k.icon size={16} aria-hidden="true" />
			<span class="word" aria-hidden="true">{k.label}</span>
		</button>
	{/each}
</div>

<style>
	.kind > button {
		padding: 0 8px;
	}

	.word {
		display: none;
	}

	@media (min-width: 721px) {
		.kind > button {
			padding: 0 10px;
		}

		.kind :global(svg) {
			display: none;
		}

		.word {
			display: inline;
		}
	}
</style>
