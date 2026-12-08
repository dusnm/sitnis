<script lang="ts">
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get, put } from '#lib/api.ts';
	import ExpenseForm from '#lib/components/ExpenseForm.svelte';
	import { message } from '#lib/messages.ts';
	import type { Expense } from '#lib/types.ts';

	let expense = $state<Expense | null>(null);
	let error = $state('');

	get<Expense>(`/expenses/${page.params.id}`)
		.then(({ data }) => (expense = data))
		.catch((err) => (error = message(err)));

	async function submit(body: object) {
		await put(`/expenses/${page.params.id}`, body);
		await goto(`/expenses/${page.params.id}`, { replace: true });
	}
</script>

<svelte:head><title>Izmena troška · Sitniš</title></svelte:head>

<p><a class="iconic" href={`/expenses/${page.params.id}`}><ArrowLeft size={16} aria-hidden="true" /> Nazad</a></p>
<h1>Izmena troška</h1>

{#if error}<div class="alert" role="alert">{error}</div>{/if}
{#if expense}
	{#if expense.invoice_number}
		<div class="notice">Fiskalni račun se ne menja; kategorije stavki menjate na stranici troška.</div>
	{:else}
		<ExpenseForm initial={expense} {submit} submitLabel="Sačuvaj izmene" />
	{/if}
{:else if !error}
	<p class="muted"><span class="spinner"></span> Učitavanje…</p>
{/if}
