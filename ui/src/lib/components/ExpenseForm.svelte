<script lang="ts">
	import Picker from '#lib/components/Picker.svelte';
	import X from '@lucide/svelte/icons/x';
	import { untrack } from 'svelte';
	import { ApiError } from '#lib/api.ts';
	import CategorySelect from '#lib/components/CategorySelect.svelte';
	import DateField from '#lib/components/DateField.svelte';
	import Field from '#lib/components/Field.svelte';
	import GroupSelect from '#lib/components/GroupSelect.svelte';
	import MemberSelect from '#lib/components/MemberSelect.svelte';
	import TimeField from '#lib/components/TimeField.svelte';
	import { currencyName, DISPLAY_CURRENCIES, fromLocalInput, money, parseMoney, toLocalInput } from '#lib/format.ts';
	import { shared } from '#lib/members.ts';
	import { fieldMessage, message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Expense } from '#lib/types.ts';

	interface Row {
		id?: string;
		name: string;
		quantity: string;
		total: string;
		category_id?: string;
	}

	let {
		initial,
		submit,
		submitLabel
	}: {
		initial?: Expense;
		submit: (body: object) => Promise<void>;
		submitLabel: string;
	} = $props();

	// The form edits its own copy; a later change to initial doesn't reset it.
	const seed = untrack(() => initial);
	const fmt = (minor: number) => (minor / 100).toFixed(2).replace('.', ',');

	let merchant = $state(seed?.merchant ?? '');
	// Whose it is: yours unless you pick another member.
	let ownerID = $state(seed?.owner_id ?? '');
	// Date and time apart, each in the Serbian format; Belgrade time.
	const initialWhen = toLocalInput(seed?.issued_at ?? new Date().toISOString());
	let issuedDate = $state(initialWhen.slice(0, 10));
	let issuedTime = $state(initialWhen.slice(11, 16));
	let currency = $state(seed?.currency ?? 'RSD');
	// The display currencies, and the expense's own if it's another one.
	const own = seed?.currency;
	const currencies: string[] = [...DISPLAY_CURRENCIES];
	if (own && !currencies.includes(own)) currencies.push(own);
	let rows = $state<Row[]>(
		seed?.items.length
			? seed.items.map((i) => ({
					id: i.id || undefined,
					name: i.name,
					quantity: String(i.quantity_milli / 1000).replace('.', ','),
					// A prefilled draft may not know the amount (NaN).
					total: Number.isFinite(i.total) ? fmt(i.total) : '',
					category_id: i.category_id
				}))
			: [{ name: '', quantity: '1', total: '' }]
	);
	// Without items: a lost receipt, known by its total, which counts
	// whole toward a group. An edited expense keeps its kind.
	let whole = $state(seed ? !seed.items.length : false);
	let wholeTotal = $state(seed && !seed.items.length ? fmt(seed.total) : '');
	let groupID = $state(seed?.category_group_id ?? '');
	let error = $state('');
	let fields = $state<Record<string, string>>({});
	let busy = $state(false);

	const sum = $derived(whole ? (parseMoney(wholeTotal) ?? 0) : rows.reduce((s, r) => s + (parseMoney(r.total) ?? 0), 0));

	function quantityMilli(s: string): number | null {
		const n = Number(s.trim().replace(',', '.'));
		return Number.isFinite(n) && n > 0 ? Math.round(n * 1000) : null;
	}

	async function onsubmit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		fields = {};

		const items = [];
		for (const [i, r] of (whole ? [] : rows).entries()) {
			const total = parseMoney(r.total);
			const q = quantityMilli(r.quantity);
			if (!r.name.trim() || total === null || q === null) {
				error = `Proverite stavku ${i + 1}: naziv, količinu i iznos (npr. 450 ili 1.234,50).`;
				return;
			}

			items.push({ id: r.id, name: r.name.trim(), quantity_milli: q, total, category_id: r.category_id || undefined });
		}

		if (!issuedDate || !issuedTime) {
			error = 'Unesite datum i vreme, npr. 2. 12. 2026. u 09:05.';
			return;
		}

		if (sum <= 0) {
			error = whole ? 'Unesite ukupan iznos, npr. 450 ili 1.234,50.' : 'Ukupan iznos mora biti veći od nule.';
			return;
		}

		busy = true;
		try {
			await submit({
				issued_at: fromLocalInput(`${issuedDate}T${issuedTime}`),
				total: sum,
				currency,
				merchant: merchant.trim(),
				items,
				category_group_id: whole ? groupID || undefined : undefined,
				owner_id: ownerID || undefined
			});
		} catch (err) {
			error = message(err);
			fields = err instanceof ApiError ? err.fields : {};
		} finally {
			busy = false;
		}
	}
</script>

<form class="stack" {onsubmit}>
	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	<div class="card stack">
		{#if shared(session.household)}
			<Field label="Za koga" error={fields.owner_id}>
				<MemberSelect value={ownerID} onchange={(id) => (ownerID = id)} />
			</Field>
		{/if}
		<Field label="Prodavac" error={fields.merchant}>
			<input bind:value={merchant} maxlength="200" required placeholder="npr. Pijaca Zeleni venac" />
		</Field>
		<div class="two">
			<div class="field">
				<span>Datum i vreme</span>
				<div class="when">
					<DateField value={issuedDate} onchange={(v) => (issuedDate = v)} label="Datum" required />
					<TimeField value={issuedTime} onchange={(v) => (issuedTime = v)} label="Vreme" required />
				</div>
				{#if fields.issued_at}<small class="error">{fieldMessage(fields.issued_at)}</small>{/if}
			</div>
			<Field label="Valuta" error={fields.currency}>
				<Picker title="Valuta" bind:value={currency} options={currencies.map((c) => ({ value: c, label: `${c} – ${currencyName(c)}` }))} />
			</Field>
		</div>
	</div>

	<div class="card stack">
		<div class="spread head">
			<h2>{whole ? 'Iznos' : 'Stavke'}</h2>
			<div class="switch mode" role="group" aria-label="Šta je poznato">
				<button type="button" class:on={!whole} aria-pressed={!whole} onclick={() => (whole = false)}>Sa stavkama</button>
				<button type="button" class:on={whole} aria-pressed={whole} onclick={() => (whole = true)}>Samo ukupan iznos</button>
			</div>
		</div>
		{#if whole}
			<p class="small muted">
				Za izgubljen račun: unesite ukupan iznos i izaberite grupu kategorija u koju se ceo račun računa. U Stavkama se prikazuje
				kao „Stavke nedostaju”.
			</p>
			<div class="two">
				<Field label="Ukupan iznos" error={fields.total}>
					<input bind:value={wholeTotal} inputmode="decimal" placeholder="npr. 1.234,50" required />
				</Field>
				<Field label="Grupa" error={fields.category_group_id}>
					<GroupSelect value={groupID} onchange={(g) => (groupID = g)} />
				</Field>
			</div>
		{:else}
		{#each rows as r, i (i)}
			<div class="item">
				<input class="name" bind:value={r.name} placeholder="Naziv" aria-label="Naziv stavke" required />
				<input class="qty" bind:value={r.quantity} inputmode="decimal" aria-label="Količina" />
				<input class="total" bind:value={r.total} inputmode="decimal" placeholder="Iznos" aria-label="Iznos" required />
				<div class="cat">
					<CategorySelect value={r.category_id} onchange={(c) => (r.category_id = c || undefined)} />
				</div>
				<button
					type="button"
					class="btn ghost small"
					aria-label="Ukloni stavku"
					disabled={rows.length === 1}
					onclick={() => rows.splice(i, 1)}><X size={16} aria-hidden="true" /></button
				>
			</div>
		{/each}
		<div class="spread">
			<button type="button" class="btn small" onclick={() => rows.push({ name: '', quantity: '1', total: '' })}>
				+ Stavka
			</button>
			<div>Ukupno: <strong class="num">{money(sum, currency)}</strong></div>
		</div>
		{/if}
	</div>

	<div class="row">
		<button class="btn primary" disabled={busy}>
			{#if busy}<span class="spinner"></span>{/if}
			{submitLabel}
		</button>
	</div>
</form>

<style>
	h2 {
		margin: 0;
	}

	/* The kind switch keeps one line; on a phone it takes a row of its own
	   under the title, so the title's width doesn't move it. */
	.head {
		flex-wrap: wrap;
	}

	.mode > button {
		white-space: nowrap;
	}

	.when {
		display: grid;
		grid-template-columns: 1fr 5.5rem;
		gap: 8px;
	}

	.error {
		color: var(--danger);
	}

	.two {
		display: grid;
		grid-template-columns: 2fr 1fr;
		gap: 12px;
	}

	.item {
		display: grid;
		grid-template-columns: 1fr 70px 110px auto auto;
		gap: 8px;
		align-items: center;
	}

	@media (max-width: 720px) {
		.two {
			grid-template-columns: 1fr;
		}

		.item {
			grid-template-columns: 1fr 64px 100px;
			padding-bottom: 12px;
			border-bottom: 1px solid var(--border);
		}

		.cat {
			grid-column: 1 / 3;
		}

		.mode {
			flex: 1 1 100%;
		}

		.mode > button {
			flex: 1;
		}
	}
</style>
