<script lang="ts">
	// The head of Domaćinstvo: the switch between managing it (members,
	// inviting, joining; /household), its categories and groups
	// (/household/categories, the same editor as Troškovi → Kategorije)
	// and its budget (/household/budget).
	import ViewSwitch from '#lib/components/ViewSwitch.svelte';

	let { view }: { view: 'manage' | 'categories' | 'budget' } = $props();

	const views = [
		{ id: 'manage', href: '/household', label: 'Upravljanje' },
		{ id: 'categories', href: '/household/categories', label: 'Kategorije i grupe' },
		{ id: 'budget', href: '/household/budget', label: 'Budžet' }
	];
</script>

<ViewSwitch section="Domaćinstvo" {views} {view} />
