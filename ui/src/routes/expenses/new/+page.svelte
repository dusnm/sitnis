<script lang="ts">
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import { goto } from '$app/navigation';
	import { post } from '#lib/api.ts';
	import ExpenseForm from '#lib/components/ExpenseForm.svelte';
	import { takeDraft } from '#lib/draft.svelte.ts';
	import type { Expense } from '#lib/types.ts';

	// Prefilled from a scanned IPS payment code, if that's how we got here.
	const initial = takeDraft() ?? undefined;

	async function submit(body: object) {
		const { data } = await post<Expense>('/expenses', { id: crypto.randomUUID(), ...body });
		await goto(`/expenses/${data.id}`, { replace: true });
	}
</script>

<svelte:head><title>Novi trošak · Sitniš</title></svelte:head>

<p><a class="iconic" href="/expenses"><ArrowLeft size={16} aria-hidden="true" /> Troškovi</a></p>
<h1>Novi trošak</h1>
{#if initial}
	<div class="notice">Popunjeno iz IPS QR koda. Proverite datum{Number.isFinite(initial.items[0]?.total) ? ' i iznos' : ' i unesite iznos'} pre čuvanja.</div>
{/if}
<ExpenseForm {initial} {submit} submitLabel="Sačuvaj" />
