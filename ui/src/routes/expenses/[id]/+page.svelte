<script lang="ts">
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import Split from '@lucide/svelte/icons/split';
	import Avatar from '#lib/components/Avatar.svelte';
	import SplitDialog from '#lib/components/SplitDialog.svelte';
	import { ask } from '#lib/dialog.svelte.ts';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onDestroy } from 'svelte';
	import { del, get, put } from '#lib/api.ts';
	import CategorySelect from '#lib/components/CategorySelect.svelte';
	import GroupSelect from '#lib/components/GroupSelect.svelte';
	import MemberSelect from '#lib/components/MemberSelect.svelte';
	import Money from '#lib/components/Money.svelte';
	import { dateTime, money, quantity } from '#lib/format.ts';
	import { addedByNote, memberName } from '#lib/members.ts';
	import { splitSummary } from '#lib/split.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Expense } from '#lib/types.ts';

	let expense = $state<Expense | null>(null);
	let error = $state('');
	let waiting = $state(false);
	let saving = $state<string | null>(null);
	let timer: ReturnType<typeof setTimeout> | undefined;
	let tries = 0;
	// Past the first minute: the portal hasn't published the items yet.
	let slow = $state(false);

	// A fresh receipt's items come from the portal: usually at once,
	// sometimes minutes later (the server keeps retrying). Checked every
	// 3 s for the first minute, then every 15 s for a quarter of an hour.
	const QUICK = 20;
	const TRIES = QUICK + 60;

	async function load() {
		try {
			const { data } = await get<Expense>(`/expenses/${page.params.id}`);
			expense = data;
			error = '';

			waiting = !!data.url && data.items.length === 0 && tries < TRIES;
			slow = tries >= QUICK;
			if (waiting) {
				tries++;
				timer = setTimeout(load, tries <= QUICK ? 3000 : 15000);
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

		// Stop checking once the page closes.
		return () => clearTimeout(timer);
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

	// A receipt without items counts whole toward its group.
	async function setGroup(groupID: string) {
		if (!expense) return;
		saving = expense.id;
		try {
			await put(`/expenses/${expense.id}/group`, { category_group_id: groupID || null });
			expense.category_group_id = groupID || undefined;
		} catch (err) {
			error = message(err);
		} finally {
			saving = null;
		}
	}

	// Gives it to another member (receipts too); its items follow.
	async function setOwner(ownerID: string) {
		if (!expense || ownerID === expense.owner_id) return;
		const previous = expense.owner_id;
		expense.owner_id = ownerID;
		saving = expense.id;
		try {
			await put(`/expenses/${expense.id}/owner`, { owner_id: ownerID });
		} catch (err) {
			expense.owner_id = previous;
			error = message(err);
		} finally {
			saving = null;
		}
	}

	async function remove() {
		if (!expense) return;
		const ok = await ask({
			title: 'Obrisati ovaj trošak?',
			message: `${expense.merchant || 'Trošak'} se briše sa svim stavkama. Ovo se ne može poništiti.`,
			confirm: 'Obriši',
			danger: true
		});
		if (!ok) return;
		try {
			await del(`/expenses/${expense.id}`);
			await goto('/expenses');
		} catch (err) {
			error = message(err);
		}
	}

	const shared = $derived((session.household?.members.length ?? 0) > 1);

	// Splitting the bill among members; refunds can't be split.
	let splitting = $state(false);
	const canSplit = $derived(shared && !!expense && expense.total > 0);
	const photoOf = (id: string) => session.household?.members.find((m) => m.user_id === id)?.photo_version;
</script>

<svelte:head><title>{expense?.merchant || 'Trošak'} · Sitniš</title></svelte:head>

<p><a class="iconic" href="/expenses"><ArrowLeft size={16} aria-hidden="true" /> Troškovi</a></p>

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
				{#if shared}
					<div class="owner muted small">
						<span>Član:</span>
						<MemberSelect value={expense.owner_id} disabled={saving === expense.id} onchange={setOwner} label="Čiji je trošak" />
						{#if addedByNote(session.household, expense)}<span>· {addedByNote(session.household, expense)}</span>{/if}
					</div>
				{/if}
			</div>
			<div class="total num"><Money amount={expense.total} currency={expense.currency} big /></div>
		</div>

		{#if expense.split}
			<div class="split stack">
				<div class="spread">
					<span class="small muted iconic"><Split size={16} aria-hidden="true" /> {splitSummary(expense.split.mode, expense.split.parts.length)}</span>
					{#if canSplit}<button class="btn small" onclick={() => (splitting = true)}>Izmeni podelu</button>{/if}
				</div>
				<ul class="parts">
					{#each expense.split.parts as p (p.user_id)}
						{@const name = memberName(session.household, p.user_id)}
						<li>
							<Avatar userID={p.user_id} version={photoOf(p.user_id)} {name} size={24} />
							<span class="who">{name}{p.user_id === session.userID ? ' (vi)' : ''}</span>
							<span class="num"><Money amount={p.amount} currency={expense.currency} /></span>
						</li>
					{/each}
				</ul>
			</div>
		{:else if canSplit}
			<div><button class="btn small iconic" onclick={() => (splitting = true)}><Split size={16} aria-hidden="true" /> Podeli račun</button></div>
		{/if}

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
		<div class="notice">
			<span class="spinner"></span>
			{slow
				? 'Poreska uprava još nije objavila stavke ovog računa; obično stignu za nekoliko minuta. Sitniš ih preuzima sam.'
				: 'Stavke se učitavaju sa portala Poreske uprave…'}
		</div>
	{:else if !expense.items.length}
		<div class="card stack">
			<p class="muted">
				{expense.url
					? 'Poreska uprava još nije objavila stavke ovog računa. Sitniš će ih preuzeti sam čim budu dostupne.'
					: 'Stavke nedostaju: ovaj trošak je unet samo sa ukupnim iznosom.'}
			</p>
			<div class="spread whole">
				<span class="small muted">Ceo račun se računa u grupu</span>
				<GroupSelect value={expense.category_group_id} disabled={saving === expense.id} onchange={setGroup} />
			</div>
		</div>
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
	<SplitDialog
		open={splitting}
		{expense}
		onclose={() => (splitting = false)}
		onsaved={(e) => {
			expense = e;
			splitting = false;
		}}
	/>
{:else if !error}
	<Skeleton variant="card" />
{/if}

<style>
	.owner {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px;
		margin-top: 6px;
	}

	h1 {
		margin: 0 0 4px;
	}

	.split {
		border-top: 1px solid var(--border);
		padding-top: 12px;
		gap: 8px;
	}

	.parts {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		gap: 6px;
	}

	.parts li {
		display: grid;
		grid-template-columns: auto 1fr auto;
		align-items: center;
		gap: 10px;
	}

	.parts .who {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.parts .num {
		font-weight: 600;
	}

	.top {
		align-items: flex-start;
	}

	.total {
		font-size: 1.4rem;
		font-weight: 700;
	}

	.whole {
		flex-wrap: wrap;
		gap: 8px;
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
