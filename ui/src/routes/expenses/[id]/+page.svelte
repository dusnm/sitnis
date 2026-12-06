<script lang="ts">
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onDestroy } from 'svelte';
	import { del, get, put } from '#lib/api.ts';
	import CategorySelect from '#lib/components/CategorySelect.svelte';
	import Money from '#lib/components/Money.svelte';
	import { dateTime, money, quantity } from '#lib/format.ts';
	import { memberName } from '#lib/members.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Expense } from '#lib/types.ts';

	let expense = $state<Expense | null>(null);
	let error = $state('');
	let waiting = $state(false);
	let saving = $state<string | null>(null);
	let timer: ReturnType<typeof setTimeout> | undefined;
	let tries = 0;

	async function load() {
		try {
			const { data } = await get<Expense>(`/expenses/${page.params.id}`);
			expense = data;
			error = '';

			// A fresh receipt: its items come from the portal in a moment.
			waiting = !!data.url && data.items.length === 0 && tries < 20;
			if (waiting) {
				tries++;
				timer = setTimeout(load, 3000);
			}
		} catch (err) {
			error = message(err);
		}
	}

	$effect(() => {
		page.params.id;
		clearTimeout(timer);
		tries = 0;
		expense = null;
		load();
	});

	onDestroy(() => clearTimeout(timer));

	async function setCategory(itemID: string, categoryID: string) {
		saving = itemID;
		try {
			await put(`/items/${itemID}/category`, { category_id: categoryID || null });
			const it = expense?.items.find((i) => i.id === itemID);
			if (it) {
				it.category_id = categoryID || undefined;
				it.category_source = 'user';
			}
		} catch (err) {
			error = message(err);
		} finally {
			saving = null;
		}
	}

	async function remove() {
		if (!expense || !confirm('Obrisati ovaj trošak sa svim stavkama?')) return;
		try {
			await del(`/expenses/${expense.id}`);
			await goto('/expenses');
		} catch (err) {
			error = message(err);
		}
	}

	const shared = $derived((session.household?.members.length ?? 0) > 1);
</script>

<svelte:head><title>{expense?.merchant || 'Trošak'} · Sitniš</title></svelte:head>

<p><a href="/expenses">← Troškovi</a></p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if expense}
	<div class="card stack">
		<div class="spread top">
			<div>
				<h1>{expense.merchant || 'Račun se učitava…'}</h1>
				<div class="muted small">
					{dateTime(expense.issued_at)}
					{#if expense.location}· {expense.location}{/if}
				</div>
				{#if shared}<div class="muted small">Dodao/la: {memberName(session.household, expense.owner_id)}</div>{/if}
			</div>
			<div class="total num"><Money amount={expense.total} currency={expense.currency} big /></div>
		</div>

		{#if expense.invoice_number}
			<div class="small muted">
				Fiskalni račun {expense.invoice_number}
				{#if expense.tax_id}· PIB {expense.tax_id}{/if}
				{#if expense.url}· <a href={expense.url} target="_blank" rel="noopener noreferrer">provera na portalu</a>{/if}
			</div>
		{/if}
	</div>

	<h2 class="items-title">Stavke</h2>
	{#if waiting}
		<div class="notice"><span class="spinner"></span> Stavke se učitavaju sa portala Poreske uprave…</div>
	{:else if !expense.items.length}
		<p class="muted">
			{expense.url ? 'Stavke još nisu stigle. Pokušajte ponovo malo kasnije.' : 'Ovaj trošak nema stavke.'}
		</p>
	{:else}
		<ul class="list card flush">
			{#each expense.items as it (it.id)}
				<li class="item">
					<div class="what">
						<div class="name">{it.name}</div>
						<div class="small muted num">{quantity(it.quantity_milli)} ×</div>
					</div>
					<CategorySelect
						value={it.category_id}
						source={it.category_source}
						disabled={saving === it.id}
						onchange={(c) => setCategory(it.id, c)}
					/>
					<div class="num amount"><Money amount={it.total} currency={expense.currency} /></div>
				</li>
			{/each}
		</ul>
	{/if}

	<div class="row actions">
		{#if !expense.invoice_number}<a class="btn" href={`/expenses/${expense.id}/edit`}>Izmeni</a>{/if}
		<button class="btn danger" onclick={remove}>Obriši</button>
	</div>
{:else if !error}
	<Skeleton variant="card" />
{/if}

<style>
	h1 {
		margin: 0 0 4px;
	}

	.top {
		align-items: flex-start;
	}

	.total {
		font-size: 1.4rem;
		font-weight: 700;
	}

	.items-title {
		margin: 24px 0 8px;
	}

	.flush {
		padding: 0;
	}

	.item {
		display: grid;
		grid-template-columns: 1fr auto auto;
		gap: 12px;
		align-items: center;
		padding: 10px var(--space);
	}

	.what {
		min-width: 0;
	}

	.name {
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.amount {
		font-weight: 600;
		text-align: right;
		min-width: 90px;
	}

	.actions {
		margin-top: 20px;
	}

	@media (max-width: 720px) {
		.item {
			grid-template-columns: 1fr auto;
		}

		.item :global(.cat) {
			grid-column: 1 / -1;
			order: 3;
		}
	}
</style>
