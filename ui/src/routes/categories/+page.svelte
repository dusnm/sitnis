<script lang="ts">
	import CategoriesEditor from '#lib/household/CategoriesEditor.svelte';
	import ExpensesHeader from '#lib/components/ExpensesHeader.svelte';
</script>

<svelte:head><title>Kategorije · Troškovi · Sitniš</title></svelte:head>

<ExpensesHeader view="categories" />
<CategoriesEditor />
