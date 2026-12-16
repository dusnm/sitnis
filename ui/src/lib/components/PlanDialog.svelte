<script lang="ts">
	// Pays an expense over time: card installments (how many, from when),
	// post-dated cheques (one row each, with its date, amount and number),
	// a deferred payment or another arrangement (rows of dates and amounts).
	// Typing a row's amount locks it and spreads the rest evenly over the
	// rows not yet changed (see rebalance in split.ts). A fee counts as
	// spending, spread over the installments equally.
	import Lock from '@lucide/svelte/icons/lock';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import { del, put } from '#lib/api.ts';
	import DateField from '#lib/components/DateField.svelte';
	import Money from '#lib/components/Money.svelte';
	import Sheet from '#lib/components/Sheet.svelte';
	import { dateText, money, parseMoney } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import {
		belgradeToday,
		CHEQUE_LIMIT,
		installmentCount,
		MAX_INSTALLMENTS,
		MIN_INSTALLMENTS,
		monthly,
		overChequeLimit,
		planMethods,
		schedule,
		validAmounts
	} from '#lib/plan.ts';
	import { rebalance } from '#lib/split.ts';
	import type { Expense, PlanMethod } from '#lib/types.ts';

	let {
		open,
		expense,
		method: initialMethod = 'card',
		onclose,
		onsaved
	}: {
		open: boolean;
		expense: Expense;
		/** The method a new plan starts with; a stored plan keeps its own. */
		method?: PlanMethod;
		onclose: () => void;
		/** The expense as stored after a save or removal. */
		onsaved: (e: Expense) => void;
	} = $props();

	interface Row {
		/** "2027-01-15", or "" while it can't be read. */
		date: string;
		/** The amount as typed. */
		text: string;
		/** Typed by the user: kept while the others take the rest. */
		locked: boolean;
		/** A cheque's number. */
		number: string;
	}

	let method = $state<PlanMethod>('card');
	let countText = $state('12');
	let first = $state('');
	let rows = $state<Row[]>([]);
	let feeText = $state('');
	let bank = $state('');
	let busy = $state(false);
	let error = $state('');

	const fmt = (minor: number) => (minor / 100).toFixed(2).replace('.', ',');
	const byRows = $derived(method !== 'card');

	// Fresh fields each time it opens: the plan as stored, or 12 monthly
	// installments from a month from today.
	function reset() {
		const p = expense.plan;
		error = '';
		method = p?.method ?? initialMethod;
		first = p?.installments[0]?.due_on ?? monthly(belgradeToday(), 2)[1]!;
		countText = String(p?.installments.length ?? 12);
		feeText = p?.fee ? fmt(p.fee) : '';
		bank = p?.bank ?? '';
		// Typed amounts are stored as their own weights; equal parts weigh 1.
		const typed = !!p && p.installments.some((i) => i.value !== 1);
		rows = (p?.installments ?? []).map((i) => ({
			date: i.due_on,
			text: fmt(i.amount),
			locked: typed,
			number: i.cheque_number ?? ''
		}));
		if (!p) fill(12);
	}

	let wasOpen = false;
	$effect(() => {
		if (open && !wasOpen) reset();
		wasOpen = open;
	});

	const count = $derived(/^\s*\d+\s*$/.test(countText) ? Number(countText) : NaN);
	const countOK = $derived(Number.isInteger(count) && count >= MIN_INSTALLMENTS && count <= MAX_INSTALLMENTS);
	// The fee in minor units; null while it can't be read.
	const fee = $derived(feeText.trim() === '' ? 0 : parseMoney(feeText));
	const feeOK = $derived(fee !== null && fee >= 0);

	// n rows, monthly from the first row's date (or the first date): the
	// rows already there keep what was typed in them.
	function fill(n: number) {
		const dates = monthly(rows[0]?.date || first, n);
		rows = Array.from({ length: n }, (_, i) => rows[i] ?? { date: dates[i] ?? '', text: '', locked: false, number: '' });
		spread();
	}

	function setCount(text: string) {
		countText = text;
		const n = /^\s*\d+\s*$/.test(text) ? Number(text) : NaN;
		if (byRows && n >= MIN_INSTALLMENTS && n <= MAX_INSTALLMENTS) fill(n);
	}

	// A new first date moves every row's date, a month apart.
	function setFirst(d: string) {
		first = d;
		if (!d) return;
		const dates = monthly(d, rows.length);
		rows.forEach((r, i) => (r.date = dates[i] ?? r.date));
	}

	function setMethod(m: PlanMethod) {
		if (m === method) return;
		method = m;
		if (m !== 'card' && countOK && rows.length !== count) fill(count);
	}

	const valueOf = (r: Row) => parseMoney(r.text);

	// Gives the rows not locked what the locked ones leave, in equal
	// shares; keep is the row just changed, which stays locked if the chain
	// starts again.
	function spread(keep?: Row) {
		const r = rebalance(
			expense.total,
			rows.map(valueOf),
			rows.map((x) => x.locked),
			keep ? rows.indexOf(keep) : -1
		);
		rows.forEach((x, i) => {
			x.locked = r.locked[i];
			if (!x.locked) x.text = fmt(r.values[i]);
		});
	}

	// An amount was typed: it's locked and the others take the rest. An
	// empty field is left alone while it's being retyped (see leave).
	function edit(r: Row, text: string) {
		r.text = text;
		if (text.trim() === '') return;
		r.locked = true;
		if (valueOf(r) === null) return;
		spread(r);
	}

	// Left empty, a row is unlocked and takes its share again.
	function leave(r: Row) {
		if (r.text.trim() !== '') return;
		r.locked = false;
		spread();
	}

	function unlock(r: Row) {
		r.locked = false;
		spread();
	}

	// Equal amounts for every row, locks cleared.
	function evenly() {
		rows.forEach((r) => (r.locked = false));
		spread();
	}

	const typed = $derived(byRows && rows.some((r) => r.locked));
	const values = $derived(rows.map(valueOf));
	const readable = $derived(values.every((v) => v !== null));
	const left = $derived(expense.total - values.reduce<number>((a, v) => a + (v ?? 0), 0));

	// What will be stored: each installment's date, amount and fee.
	const preview = $derived.by(() => {
		const dates = byRows ? rows.map((r) => r.date) : countOK ? monthly(first, count) : [];
		const weights = typed ? values.map((v) => v ?? 0) : dates.map(() => 1);
		const s = schedule(expense.total, feeOK ? (fee ?? 0) : 0, weights);

		return { dates, ...s };
	});

	const ok = $derived(
		feeOK &&
			countOK &&
			(byRows
				? rows.length >= MIN_INSTALLMENTS &&
					rows.length <= MAX_INSTALLMENTS &&
					rows.every((r) => r.date !== '') &&
					(!typed || (readable && validAmounts(expense.total, values as number[])))
				: first !== '')
	);

	const overLimit = $derived(overChequeLimit(method, expense.currency, preview.amounts, preview.fees));
	const overRow = (i: number) =>
		method === 'cheques' && expense.currency === 'RSD' && (preview.amounts[i] ?? 0) + (preview.fees[i] ?? 0) > CHEQUE_LIMIT;

	async function save() {
		if (!ok || busy) return;
		busy = true;
		error = '';
		const base = { method, fee: fee ?? 0, bank: bank.trim() };
		const body = byRows
			? {
					...base,
					installments: rows.map((r, i) => ({
						due_on: r.date,
						amount: typed ? values[i] : undefined,
						cheque_number: method === 'cheques' && r.number.trim() ? r.number.trim() : undefined
					}))
				}
			: { ...base, count, first_due_on: first };
		try {
			const { data } = await put<Expense>(`/expenses/${expense.id}/plan`, body);
			onsaved(data);
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	async function remove() {
		busy = true;
		error = '';
		try {
			await del(`/expenses/${expense.id}/plan`);
			onsaved({ ...expense, plan: undefined });
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	const each = $derived((preview.amounts[0] ?? 0) + (preview.fees[0] ?? 0));
	const even = $derived(preview.amounts.every((a, i) => a + (preview.fees[i] ?? 0) === each));
</script>

<Sheet {open} {onclose} labelledby="plan-title" describedby="plan-help" width={720} fit>
	<h2 id="plan-title">Plaćeno na rate</h2>
	<p id="plan-help" class="small muted">
		Svaka rata se računa kao trošak onog dana kada dospeva, a naknada se deli na rate. Račun je <Money
			amount={expense.total}
			currency={expense.currency}
			on={expense.issued_at}
		/>.
	</p>

	<div class="modes" role="radiogroup" aria-label="Kako se plaća">
		{#each planMethods as m (m.method)}
			<button
				type="button"
				role="radio"
				aria-checked={method === m.method}
				class="mode"
				class:on={method === m.method}
				disabled={busy}
				onclick={() => setMethod(m.method)}>{m.label}</button
			>
		{/each}
	</div>

	<div class="fields">
		<label class="field">
			<span class="small muted">{method === 'cheques' ? 'Broj čekova' : 'Broj rata'}</span>
			<input
				value={countText}
				oninput={(e) => setCount(e.currentTarget.value)}
				inputmode="numeric"
				aria-invalid={!countOK}
				disabled={busy}
			/>
		</label>
		<div class="field">
			<span class="small muted">{method === 'cheques' ? 'Prvi ček' : 'Prva rata'}</span>
			<DateField value={first} onchange={setFirst} label={method === 'cheques' ? 'Datum prvog čeka' : 'Datum prve rate'} />
		</div>
	</div>
	{#if !countOK}<p class="small bad">Broj rata je od {MIN_INSTALLMENTS} do {MAX_INSTALLMENTS}.</p>{/if}

	{#if byRows}
		<ol class="rows sheet-scroll">
			{#each rows as r, i (i)}
				<li class="row" class:cheque={method === 'cheques'}>
					<span class="n small muted">{i + 1}.</span>
					<DateField value={r.date} onchange={(d) => (r.date = d)} label={`Datum ${i + 1}.`} required />
					<span class="value">
						{#if r.locked}
							<button
								type="button"
								class="lock"
								title="Ovaj iznos ste uneli; ostali dele ostatak. Kliknite da ga oslobodite."
								aria-label={`Oslobodi iznos ${i + 1}.`}
								disabled={busy}
								onclick={() => unlock(r)}><Lock size={14} aria-hidden="true" /></button
							>
						{:else}
							<span class="lock" aria-hidden="true"></span>
						{/if}
						<input
							value={r.text}
							oninput={(e) => edit(r, e.currentTarget.value)}
							onblur={() => leave(r)}
							class:locked={r.locked}
							class:over={overRow(i)}
							inputmode="decimal"
							aria-label={`Iznos ${i + 1}.`}
							disabled={busy}
						/>
					</span>
					{#if method === 'cheques'}
						<input
							class="number"
							bind:value={r.number}
							placeholder="Broj čeka"
							aria-label={`Broj čeka ${i + 1}.`}
							maxlength={40}
							disabled={busy}
						/>
					{/if}
				</li>
			{/each}
		</ol>

		<p class="small muted">Kada promenite neki iznos, on ostaje takav, a ostatak se jednako deli ostalima.</p>
		<div class="spread left small">
			<span class:bad={readable && left !== 0} class="muted">
				{#if !readable}
					Upišite iznose brojevima.
				{:else if left === 0}
					Sve je raspodeljeno.
				{:else if left > 0}
					Preostalo: {money(left, expense.currency)}
				{:else}
					Previše za {money(-left, expense.currency)}
				{/if}
			</span>
			<button type="button" class="link" onclick={evenly} disabled={busy}>Raspodeli jednako</button>
		</div>
	{:else if countOK && preview.dates.length}
		<p class="small muted preview">
			{installmentCount(method, preview.dates.length)}
			{#if even}po {money(each, expense.currency)}{:else}od oko {money(each, expense.currency)}{/if}, od {dateText(
				preview.dates[0]!
			)} do {dateText(preview.dates.at(-1)!)}.
		</p>
	{/if}

	{#if overLimit}
		<p class="small warn iconic">
			<TriangleAlert size={16} aria-hidden="true" /> Ček je obično najviše {money(CHEQUE_LIMIT, 'RSD')}; proverite iznose.
		</p>
	{/if}

	<div class="fields">
		<label class="field">
			<span class="small muted">Naknada ili kamata (nije obavezno)</span>
			<input bind:value={feeText} inputmode="decimal" placeholder="0,00" aria-invalid={!feeOK} disabled={busy} />
		</label>
		<label class="field">
			<span class="small muted">Banka (nije obavezno)</span>
			<input bind:value={bank} maxlength={100} placeholder="npr. Intesa" disabled={busy} />
		</label>
	</div>
	{#if !feeOK}<p class="small bad">Upišite naknadu brojem, na primer 600,00.</p>{/if}
	{#if feeOK && fee}
		<p class="small muted">Ukupno sa naknadom: {money(expense.total + (fee ?? 0), expense.currency)}</p>
	{/if}

	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	<div class="actions">
		{#if expense.plan}
			<button type="button" class="btn remove" disabled={busy} onclick={remove}>Ukloni plan</button>
		{/if}
		<button type="button" class="btn" disabled={busy} onclick={onclose}>Otkaži</button>
		<button type="button" class="btn primary" disabled={!ok || busy} onclick={save}>Sačuvaj</button>
	</div>
</Sheet>

<style>
	h2 {
		margin: 0;
		font-size: 1.125rem;
	}

	p {
		margin: 0;
	}

	.modes {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 4px;
		padding: 4px;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		margin-top: 4px;
	}

	.mode {
		min-height: 36px;
		padding: 0 8px;
		white-space: nowrap;
		border: 0;
		border-radius: calc(var(--radius) - 3px);
		background: none;
		color: var(--muted);
		font: inherit;
		font-weight: 500;
		cursor: pointer;
	}

	.mode.on {
		background: var(--accent-soft, color-mix(in srgb, var(--accent) 16%, transparent));
		color: var(--text);
	}

	.fields {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 10px;
	}

	.field {
		display: grid;
		gap: 4px;
		min-width: 0;
	}

	/* A long plan (up to 36 rows) scrolls here (sheet-scroll), so the
	   settings above and the buttons below stay in view. */
	.rows {
		list-style: none;
		margin: 0;
		padding: 0 4px 0 0;
		display: grid;
		align-content: start;
	}

	.row {
		display: grid;
		grid-template-columns: 2.2em minmax(0, 1fr) auto;
		align-items: center;
		gap: 8px;
		min-height: 44px;
		border-bottom: 1px solid var(--border);
	}

	.row.cheque {
		grid-template-columns: 2.2em minmax(0, 1fr) auto 11em;
	}

	.row:last-child {
		border-bottom: 0;
	}

	.n {
		text-align: right;
	}

	.value {
		display: flex;
		align-items: center;
		gap: 4px;
	}

	.lock {
		flex: none;
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 28px;
		height: 28px;
		padding: 0;
		border: 0;
		border-radius: var(--radius-sm);
		background: none;
		color: var(--accent);
		cursor: pointer;
	}

	.lock:hover {
		background: var(--accent-soft);
	}

	.value input {
		width: 112px;
		min-height: 36px;
		text-align: right;
	}

	.value input.locked {
		border-color: var(--accent);
	}

	.value input.over {
		border-color: var(--danger);
	}

	.number {
		min-height: 36px;
		min-width: 0;
	}

	.left {
		gap: 8px;
		flex-wrap: wrap;
	}

	.bad {
		color: var(--danger);
	}

	.warn {
		color: var(--danger);
		gap: 6px;
	}

	.link {
		border: 0;
		background: none;
		padding: 0;
		color: var(--accent);
		font: inherit;
		cursor: pointer;
	}

	.actions {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 8px;
	}

	.remove {
		margin-right: auto;
		color: var(--danger);
	}

	@media (max-width: 560px) {
		.modes {
			grid-template-columns: repeat(2, 1fr);
		}

		.fields {
			grid-template-columns: 1fr;
		}

		.actions {
			flex-direction: column-reverse;
		}

		.actions .btn {
			min-height: 46px;
		}

		.remove {
			margin-right: 0;
		}

		/* The date and amount on one line, a cheque's number under them. */
		.row,
		.row.cheque {
			grid-template-columns: 2.2em minmax(0, 1fr) auto;
			row-gap: 4px;
			padding: 6px 0;
		}

		.number {
			grid-column: 2 / -1;
		}

		.value input {
			width: 96px;
		}
	}
</style>
