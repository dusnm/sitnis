<script lang="ts">
	// The head of the Troškovi tab: the switch between the receipts
	// (Računi, /expenses), their items (Stavke, /items) and the household's
	// categories (Kategorije, /categories), and the view's controls in the
	// rest of the row. Scanning has its own tab, adding by hand the
	// header's +. Računi and Stavke share their filters, so switching
	// between them keeps the filters (not the page).
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import ViewSwitch from '#lib/components/ViewSwitch.svelte';
	import { filterSearch, readFilters } from '#lib/filters.ts';

	type View = 'expenses' | 'items' | 'categories';
	let { view, extra }: { view: View; extra?: Snippet } = $props();

	const filters = $derived(view === 'categories' ? '' : filterSearch(readFilters(page.url.searchParams)));
	// Who paid a line is Stavke's own filter: Računi go without it.
	const receipts = $derived(view === 'categories' ? '' : filterSearch({ ...readFilters(page.url.searchParams), outside: '' }));
	const views = $derived([
		{ id: 'expenses', href: '/expenses' + receipts, label: 'Računi' },
		{ id: 'items', href: '/items' + filters, label: 'Stavke' },
		{ id: 'categories', href: '/categories', label: 'Kategorije' }
	]);
</script>

<ViewSwitch section="Troškovi" {views} {view} {extra} />
