<script lang="ts">
	// The head of the Troškovi tab, in one row: the switch between the
	// receipts (Računi, /expenses), their items (Stavke, /items) and the
	// household's categories (Kategorije, /categories), the view's filter,
	// and adding by hand. Scanning has its own tab.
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
	<div class="end">
		{@render extra?.()}
		<a class="btn primary" href="/expenses/new" aria-label="Dodaj ručno"><span class="long">Dodaj ručno</span><span class="short">+ Dodaj</span></a>
	</div>
</div>

<style>
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		margin-bottom: 16px;
	}

	.end {
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
	}

	/* As tall as the buttons beside it. */
	.big > a {
		display: inline-flex;
		align-items: center;
		min-height: 34px;
		padding: 0 16px;
		font-size: 1rem;
		font-weight: 600;
	}

	/* Never squeezed onto two lines; the filter beside it gives way. */
	.end .btn {
		flex-shrink: 0;
		white-space: nowrap;
	}

	.short {
		display: none;
	}

	@media (max-width: 720px) {
		.head,
		.end {
			gap: 6px;
		}

		.big > a {
			min-height: 28px;
			padding: 0 8px;
			font-size: 0.875rem;
		}

		.long {
			display: none;
		}

		.short {
			display: inline;
		}

		/* Like .btn.small, beside the Filteri button. */
		.end .btn {
			min-height: 32px;
			padding: 0 10px;
			font-size: 0.875rem;
			white-space: nowrap;
		}
	}
</style>
