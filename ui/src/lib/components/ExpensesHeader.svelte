<script lang="ts">
	// The head of the Troškovi tab, in one row: the switch between the
	// receipts (Računi, /expenses), their items (Stavke, /items) and the
	// household's categories (Kategorije, /categories), and the view's filter
	// in the rest of the row. Scanning has its own tab, adding by hand the
	// header's +.
	import type { Snippet } from 'svelte';

	type View = 'expenses' | 'items' | 'categories';
	let { view, extra }: { view: View; extra?: Snippet } = $props();

	const views: { id: View; href: string; label: string }[] = [
		{ id: 'expenses', href: '/expenses', label: 'Računi' },
		{ id: 'items', href: '/items', label: 'Stavke' },
		{ id: 'categories', href: '/categories', label: 'Kategorije' }
	];
</script>

<div class="head">
	<h1 class="sr-only">Troškovi · {views.find((v) => v.id === view)?.label}</h1>
	<nav class="switch big" aria-label="Prikaz troškova">
		{#each views as v (v.id)}
			<a href={v.href} class:on={view === v.id} aria-current={view === v.id ? 'page' : undefined}>{v.label}</a>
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

	/* The view's filter takes the rest of the row. */
	.end {
		flex: 1;
		display: flex;
		justify-content: flex-end;
		align-items: center;
		gap: 8px;
		min-width: 0;
	}

	/* As tall as the controls beside it. */
	.big > a {
		display: inline-flex;
		align-items: center;
		min-height: 34px;
		padding: 0 16px;
		font-size: 1rem;
		font-weight: 600;
	}

	@media (max-width: 720px) {
		/* On the narrowest phones the view's controls go under the switch. */
		.head {
			flex-wrap: wrap;
			gap: 8px 6px;
		}

		.end {
			gap: 6px;
			min-width: max-content;
		}

		.big > a {
			min-height: 28px;
			padding: 0 6px;
			font-size: 0.875rem;
		}
	}
</style>
