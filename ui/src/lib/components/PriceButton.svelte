<script lang="ts">
	// An item's name that opens its price history: it reads as the name,
	// with a small chart mark after it, and turns the accent color on hover.
	// A discount line has no price to follow, so it stays plain text.
	import ChartLine from '@lucide/svelte/icons/chart-line';

	let { name, disabled = false, onclick }: { name: string; disabled?: boolean; onclick: () => void } = $props();
</script>

{#if disabled}
	<div class="name">{name}</div>
{:else}
	<button type="button" class="name link" title="Cena kroz vreme" aria-label={`${name}, cena kroz vreme`} {onclick}>
		{name}<ChartLine class="mark" size={14} aria-hidden="true" />
	</button>
{/if}

<style>
	.name {
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.link {
		display: inline;
		padding: 0;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		font-weight: 500;
		text-align: start;
		cursor: pointer;
		border-radius: 4px;
	}

	.link :global(.mark) {
		margin-left: 6px;
		vertical-align: -1px;
		color: var(--muted);
		opacity: 0.7;
		transition:
			opacity 0.15s,
			color 0.15s;
	}

	.link:hover,
	.link:focus-visible {
		color: var(--accent);
	}

	.link:hover :global(.mark),
	.link:focus-visible :global(.mark) {
		color: var(--accent);
		opacity: 1;
	}

	.link:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
</style>
