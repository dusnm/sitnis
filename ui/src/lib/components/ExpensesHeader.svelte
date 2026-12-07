<script lang="ts">
	// The head of the Troškovi tab: the switch between the receipts
	// (Računi, /expenses), their items (Stavke, /items) and the household's
	// categories (Kategorije, /categories), and the view's controls in the
	// rest of the row; on phones, each on a full row of its own. Scanning
	// has its own tab, adding by hand the header's +. Računi and Stavke
	// share their filters, so switching between them keeps the filters
	// (not the page).
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import { filterSearch, readFilters } from '#lib/filters.ts';

	type View = 'expenses' | 'items' | 'categories';
	let { view, extra }: { view: View; extra?: Snippet } = $props();

	const views: { id: View; href: string; label: string }[] = [
		{ id: 'expenses', href: '/expenses', label: 'Računi' },
		{ id: 'items', href: '/items', label: 'Stavke' },
		{ id: 'categories', href: '/categories', label: 'Kategorije' }
	];

	const filters = $derived(view === 'categories' ? '' : filterSearch(readFilters(page.url.searchParams)));
</script>

<div class="head">
	<h1 class="sr-only">Troškovi · {views.find((v) => v.id === view)?.label}</h1>
	<nav class="switch big" aria-label="Prikaz troškova">
		{#each views as v (v.id)}
			<a href={v.id === 'categories' ? v.href : v.href + filters} class:on={view === v.id} aria-current={view === v.id ? 'page' : undefined}>{v.label}</a>
		{/each}
	</nav>
	{#if extra}<div class="end">{@render extra()}</div>{/if}
</div>

<style>
	.head {
		display: flex;
		align-items: center;
		gap: 12px;
		margin-bottom: 16px;
	}

	/* The view's controls take the rest of the row. */
	.end {
		flex: 1;
		display: flex;
		justify-content: flex-end;
		align-items: center;
		gap: 8px;
		min-width: 0;
	}

	/* The views a little wider than the shared .switch's choices. */
	.big > a {
		padding: 0 14px;
	}

	@media (max-width: 720px) {
		/* On phones the switch has a row of its own, its views sharing it
		   evenly, and the view's controls the full row under it. */
		.head {
			flex-direction: column;
			align-items: stretch;
			gap: 8px;
		}

		.switch {
			display: flex;
		}

		.big > a {
			flex: 1;
			padding: 0 6px;
		}

		.end {
			gap: 8px;
		}

		.end > :global(*) {
			flex: 1;
		}
	}
</style>
