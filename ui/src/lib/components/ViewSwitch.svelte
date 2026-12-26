<script lang="ts" module>
	export interface View {
		id: string;
		href: string;
		label: string;
	}
</script>

<script lang="ts">
	// A section's tabs, each its own page, as Troškovi's (Računi, Stavke,
	// Kategorije) and Domaćinstvo's (Upravljanje, Kategorije i grupe,
	// Budžet), with the view's controls in the rest of the row; on phones,
	// each on a full row of its own.
	import type { Snippet } from 'svelte';

	let {
		section,
		views,
		view,
		extra
	}: {
		/** The section's name, for the page's heading and the tabs' label. */
		section: string;
		views: View[];
		view: string;
		extra?: Snippet;
	} = $props();
</script>

<div class="head">
	<h1 class="sr-only">{section} · {views.find((v) => v.id === view)?.label}</h1>
	<nav class="switch big" aria-label={`Prikaz: ${section}`}>
		{#each views as v (v.id)}
			<a href={v.href} class:on={view === v.id} aria-current={view === v.id ? 'page' : undefined}>{v.label}</a>
		{/each}
	</nav>
	{#if extra}<div class="end">{@render extra()}</div>{/if}
</div>

<style>
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 12px;
		margin-bottom: 16px;
	}

	.switch {
		flex: none;
	}

	/* The view's controls take the rest of the row; when they don't fit
	   beside the tabs (a narrow window beside the menu), a row of their
	   own under them, never over them. */
	.end {
		flex: 1 0 auto;
		display: flex;
		justify-content: flex-end;
		align-items: center;
		gap: 8px;
	}

	/* The views a little wider than the shared .switch's choices. */
	.big > a {
		padding: 0 14px;
	}

	@media (max-width: 720px) {
		/* On phones the switch has a row of its own, and the view's
		   controls the full row under it. */
		.head {
			flex-direction: column;
			align-items: stretch;
			gap: 8px;
		}

		.switch {
			display: flex;
		}

		/* Each as wide as its label needs, the rest shared evenly, so a
		   longer one (Kategorije i grupe) stays on one line. */
		.big > a {
			flex: 1 1 auto;
			padding: 0 6px;
			white-space: nowrap;
		}

		.end {
			gap: 8px;
		}

		.end > :global(*) {
			flex: 1;
		}
	}
</style>
