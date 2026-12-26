<script lang="ts">
	// The button at the end of an item's row that opens its price history.
	// A discount line has no price to follow: it gets an empty slot of the
	// same size instead, so the rows' amounts stay in one column. Lists
	// place it by its class, pricebtn.
	import ChartLine from '@lucide/svelte/icons/chart-line';

	let { name, disabled = false, onclick }: { name: string; disabled?: boolean; onclick: () => void } = $props();
</script>

{#if disabled}
	<span class="pricebtn slot" aria-hidden="true"></span>
{:else}
	<button type="button" class="pricebtn" title="Cena kroz vreme" aria-label={`Cena kroz vreme: ${name}`} {onclick}>
		<ChartLine size={18} aria-hidden="true" />
	</button>
{/if}

<style>
	.pricebtn {
		display: inline-grid;
		place-items: center;
		width: 36px;
		height: 36px;
		align-self: center;
		justify-self: end;
	}

	button {
		padding: 0;
		border: 1px solid transparent;
		border-radius: 50%;
		background: none;
		color: var(--muted);
		cursor: pointer;
		transition:
			color 0.15s,
			background-color 0.15s,
			border-color 0.15s;
	}

	button:hover {
		color: var(--accent);
		background: color-mix(in srgb, var(--accent) 10%, transparent);
		border-color: color-mix(in srgb, var(--accent) 25%, transparent);
	}

	button:focus-visible {
		color: var(--accent);
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
</style>
