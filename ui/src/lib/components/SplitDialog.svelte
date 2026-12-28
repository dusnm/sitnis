<script lang="ts">
	// Divides a bill in two steps. First, what of it was the household's,
	// when people outside it had the rest and paid it back (OwnItems); then,
	// if you like, the household's part among its members: equally, by
	// percentages, by amounts or by items (who had each line, ItemAssign).
	// Each member's part counts as their
	// spending; the owner's is what the others' leave, so the owner may also
	// leave themself out. Typing a member's value locks it and spreads the
	// rest evenly over the members not yet changed (see rebalance in
	// split.ts). A bill with a payment plan has only the second step, a
	// household of one only the first.
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import Lock from '@lucide/svelte/icons/lock';
	import ItemAssign from '#lib/components/ItemAssign.svelte';
	import OwnItems from '#lib/components/OwnItems.svelte';
	import { del, put } from '#lib/api.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import Money from '#lib/components/Money.svelte';
	import Sheet from '#lib/components/Sheet.svelte';
	import { money, parseMoney } from '#lib/format.ts';
	import { memberChoices } from '#lib/members.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import {
		amounts,
		choiceOf,
		formatPercent,
		itemTotals,
		piecesDone,
		type LineChoice,
		parsePercent,
		rebalance,
		remaining,
		splitModes,
		splitOrder,
		valid,
		weights,
		PERCENT_TOTAL
	} from '#lib/split.ts';
	import { canMarkOutside, householdLines, outsideOf, oursOf } from '#lib/outside.ts';
	import type { Expense, SplitMode } from '#lib/types.ts';

	type Step = 'own' | 'split';

	let {
		open,
		expense,
		start,
		onclose,
		onsaved,
		onstored
	}: {
		open: boolean;
		expense: Expense;
		/** The step it opens at; the first it has by default. */
		start?: Step;
		onclose: () => void;
		/** The expense as stored after a save or removal. */
		onsaved: (e: Expense) => void;
		/** The expense as stored when the first step saved but the second failed: the dialog stays open. */
		onstored?: (e: Expense) => void;
	} = $props();

	const shared = $derived((session.household?.members.length ?? 0) > 1);
	const steps = $derived([...(canMarkOutside(expense) ? (['own'] as const) : []), ...(shared ? (['split'] as const) : [])]);
	let step = $state<Step>('own');

	// The first step: how much of each line was yours, or what others gave back.
	let ours = $state(new Map<string, number>());
	let typed = $state('');
	const others = $derived(steps.includes('own') ? outsideOf(expense, ours, typed) : (expense.outside ?? 0));
	const ownOK = $derived(others !== null && others >= 0 && expense.total - others > 0);

	interface Row {
		id: string;
		label: string;
		photo?: string;
		on: boolean;
		/** The value as typed: a percentage or an amount. */
		text: string;
		/** Typed by the user: kept while the others take the rest. */
		locked: boolean;
	}

	let mode = $state<SplitMode>('equal');
	// By items: who had each line, by item ID (a line not in it is shared).
	let choices = $state<Record<string, LineChoice>>({});
	let rows = $state<Row[]>([]);
	let busy = $state(false);
	let error = $state('');

	// What the household divides: the bill less what people outside it had.
	const bill = $derived(expense.total - (others ?? 0));

	const fmt = (minor: number) => (minor / 100).toFixed(2).replace('.', ',');

	// Fresh rows each time it opens: the split as stored, or everyone equally.
	function reset() {
		// Marks as stored; a bill not yet divided starts with nothing marked.
		ours = expense.outside || expense.split ? oursOf(expense) : new Map(expense.items.map((it) => [it.id, 0]));
		typed = expense.outside && !expense.items.length ? fmt(expense.outside) : '';
		step = start && steps.includes(start) ? start : (steps[0] ?? 'split');
		const h = session.household;
		const parts = new Map((expense.split?.parts ?? []).map((p) => [p.user_id, p]));
		mode = expense.split?.mode ?? 'equal';
		error = '';
		const members = [...parts.keys()];
		choices =
			mode === 'items'
				? Object.fromEntries(
						expense.items.filter((it) => it.split?.length).map((it) => [it.id, choiceOf(it.split, members, it.quantity_milli - (it.outside_quantity_milli ?? 0))])
					)
				: {};
		rows = memberChoices(h, expense.owner_id).map((c) => {
			const p = parts.get(c.id);
			const value = p ? (mode === 'percent' ? formatPercent(p.value) : mode === 'amounts' ? fmt(p.value) : '') : '';
			return {
				id: c.id,
				label: c.label,
				photo: h?.members.find((m) => m.user_id === c.id)?.photo_version,
				on: expense.split ? !!p : true,
				text: value,
				locked: false
			};
		});
	}

	let wasOpen = false;
	$effect(() => {
		if (open && !wasOpen) reset();
		wasOpen = open;
	});

	const chosen = $derived(rows.filter((r) => r.on));

	// By items: the household's lines (as step 1 now has them), each line's
	// choice among the chosen members (a line of a member left out is
	// shared), and what each member's lines come to.
	const lines = $derived(householdLines(expense.items, ours));
	const byItems = $derived(lines.length > 0);
	const modes = $derived(splitModes.filter((m) => m.mode !== 'items' || byItems));
	const chosenIDs = $derived(chosen.map((r) => r.id));
	function effective(id: string): LineChoice {
		const c = choices[id] ?? { kind: 'shared' };
		return c.kind === 'one' && !chosenIDs.includes(c.user) ? { kind: 'shared' } : c;
	}
	const itemParts = $derived(
		itemTotals(
			lines.map((l) => ({ amount: l.amount, choice: effective(l.item.id) })),
			expense.owner_id,
			chosenIDs
		)
	);
	const itemsOK = $derived(
		chosen.length >= 2 &&
			bill > 0 &&
			lines.every((l) => piecesDone(effective(l.item.id), l.quantity, chosenIDs)) &&
			[...itemParts.values()].every((v) => v >= 0)
	);

	// Each chosen row's value for the mode; null where it can't be read.
	function valueOf(r: Row): number | null {
		if (mode === 'equal') return 1;
		return mode === 'percent' ? parsePercent(r.text) : parseMoney(r.text);
	}

	const values = $derived(chosen.map(valueOf));
	const readable = $derived(values.every((v) => v !== null));
	const nums = $derived(values.map((v) => v ?? 0));
	const left = $derived(remaining(mode, bill, nums));
	const ok = $derived(mode === 'items' ? itemsOK : readable && valid(mode, bill, nums));

	// What each member's part comes to, spread as the server will.
	const preview = $derived.by(() => {
		if (mode === 'items') return itemParts;
		const out = new Map<string, number>();
		if (!readable || nums.some((v) => v <= 0)) return out;
		const ids = splitOrder(
			expense.owner_id,
			chosen.map((r) => r.id)
		);
		const byID = new Map(chosen.map((r, i) => [r.id, nums[i]]));
		const parts = amounts(
			bill,
			weights(
				mode,
				ids.map((id) => byID.get(id) ?? 0)
			)
		);
		ids.forEach((id, i) => out.set(id, parts[i]));

		return out;
	});

	const show = (v: number) => (mode === 'percent' ? formatPercent(v) : fmt(v));

	// Gives the members not locked what the locked ones leave, in equal
	// shares; keep is the member just changed, who stays locked if the
	// chain starts again.
	function spread(keep?: Row) {
		if (mode === 'equal' || mode === 'items') return;
		const rs = chosen;
		const r = rebalance(
			mode === 'percent' ? PERCENT_TOTAL : bill,
			rs.map(valueOf),
			rs.map((x) => x.locked),
			keep ? rs.indexOf(keep) : -1
		);
		rs.forEach((x, i) => {
			x.locked = r.locked[i];
			if (!x.locked) x.text = show(r.values[i]);
		});
	}

	// A member's value was typed: it's locked and the others take the rest.
	// An empty field is left alone while it's being retyped (see leave).
	function edit(r: Row, text: string) {
		r.text = text;
		if (text.trim() === '') return;
		r.locked = true;
		if (valueOf(r) === null) return;
		spread(r);
	}

	// Left empty, a member is unlocked and takes their share again.
	function leave(r: Row) {
		if (r.text.trim() !== '') return;
		r.locked = false;
		spread();
	}

	function unlock(r: Row) {
		r.locked = false;
		spread();
	}

	// Members join or leave: the unlocked ones share the rest again.
	function toggle(r: Row) {
		if (!r.on) r.locked = false;
		spread();
	}

	// Equal shares for every chosen member, locks cleared.
	function evenly() {
		rows.forEach((r) => (r.locked = false));
		spread();
	}

	function setMode(m: SplitMode) {
		if (m === mode) return;
		mode = m;
		if (m !== 'equal' && m !== 'items') evenly();
	}

	// To the household's split: its rows share what's left now.
	function toSplit() {
		if (!ownOK) return;
		step = 'split';
		if (!rows.some((r) => r.locked)) spread();
	}

	// Stores the first step, when the bill has it: the others' part, or
	// none. The server follows a split to the new part (in proportion).
	async function storeOwn(): Promise<Expense> {
		if (!steps.includes('own')) return expense;
		if (!others) {
			if (!expense.outside) return expense;
			return (await del<Expense>(`/expenses/${expense.id}/outside`)).data;
		}

		const body = expense.items.length
			? {
					items: expense.items
						.map((it) => ({ item_id: it.id, quantity_milli: it.quantity_milli - (ours.get(it.id) ?? 0) }))
						.filter((x) => x.quantity_milli > 0)
				}
			: { amount: others };

		return (await put<Expense>(`/expenses/${expense.id}/outside`, body)).data;
	}

	// Saves what the dialog shows: the first step, and on the second the
	// split too (split), or with it taken off (unsplit).
	async function save(what: 'own' | 'split' | 'unsplit') {
		if (busy || !ownOK || (what === 'split' && !ok)) return;
		busy = true;
		error = '';
		let stored: Expense | null = null;
		try {
			stored = await storeOwn();
			if (what === 'split') {
				const { data } = await put<Expense>(
					`/expenses/${expense.id}/split`,
					mode === 'items'
						? { mode, parts: chosen.map((r) => ({ user_id: r.id, value: 1 })), items: itemsBody() }
						: { mode, parts: chosen.map((r, i) => ({ user_id: r.id, value: mode === 'equal' ? 1 : nums[i] })) }
				);
				stored = data;
			} else if (what === 'unsplit') {
				await del(`/expenses/${expense.id}/split`);
				stored = { ...stored, split: undefined };
			}
			onsaved(stored);
		} catch (err) {
			error = message(err);
			if (stored && stored !== expense) onstored?.(stored);
		} finally {
			busy = false;
		}
	}

	// Who had each line, for the server: shared lines are left out.
	type LineBody = { item_id: string; user_id?: string; pieces?: { user_id: string; quantity_milli: number }[] };
	function itemsBody(): LineBody[] {
		return lines.flatMap((l): LineBody[] => {
			const c = effective(l.item.id);
			if (c.kind === 'one') return [{ item_id: l.item.id, user_id: c.user }];
			if (c.kind === 'pieces') {
				const pieces = chosenIDs.flatMap((u) => ((c.pieces[u] ?? 0) > 0 ? [{ user_id: u, quantity_milli: c.pieces[u] }] : []));
				return pieces.length === 1 ? [{ item_id: l.item.id, user_id: pieces[0].user_id }] : [{ item_id: l.item.id, pieces }];
			}
			return [];
		});
	}

	const unit = $derived(mode === 'percent' ? '%' : expense.currency);
</script>

<Sheet {open} {onclose} labelledby="split-title" glow fit roomy width={(step === 'own' && steps.includes('own')) || mode === 'items' ? 900 : 640}>
	<h2 id="split-title">Raspodeli račun</h2>

	{#if steps.length > 1}
		<ol class="steps" aria-label="Koraci">
			<li>
				<button type="button" class="step" class:on={step === 'own'} aria-current={step === 'own' ? 'step' : undefined} disabled={busy} onclick={() => (step = 'own')}
					><span class="n">1</span> <span class="wide-only">Šta je bilo vaše</span><span class="phone-only">Vaše</span></button
				>
			</li>
			<li>
				<button
					type="button"
					class="step"
					class:on={step === 'split'}
					aria-current={step === 'split' ? 'step' : undefined}
					disabled={busy || !ownOK}
					onclick={toSplit}><span class="n">2</span> <span class="wide-only">Podela u domaćinstvu</span><span class="phone-only">Podela</span></button
				>
			</li>
		</ol>
	{/if}

	{#if step === 'own'}
		<OwnItems {expense} bind:ours bind:typed {busy} />
		{#if expense.split && shared}
			<p class="small muted">Raspodela među članovima prati vaš deo; izmenite je u sledećem koraku.</p>
		{/if}
		{#if error}<div class="alert" role="alert">{error}</div>{/if}

		<div class="actions">
			<button type="button" class="btn" disabled={busy} onclick={onclose}>Otkaži</button>
			{#if steps.includes('split')}
				<button type="button" class="btn iconic" disabled={busy || !ownOK} onclick={toSplit}
					>Podeli u domaćinstvu <ArrowRight size={16} aria-hidden="true" /></button
				>
			{/if}
			<button type="button" class="btn primary" disabled={busy || !ownOK} onclick={() => save('own')}>Sačuvaj</button>
		</div>
	{:else}
	<p class="small muted">
		Deo svakog člana računa se kao njegov trošak. Deli se {others ? 'vaš deo računa (ostatak su platili drugi)' : 'ceo račun'}:
		<strong class="nowrap"><Money amount={bill} currency={expense.currency} on={expense.issued_at} /></strong>
	</p>

	<div class="modes" role="radiogroup" aria-label="Kako se raspodeljuje">
		{#each modes as m (m.mode)}
			<button
				type="button"
				role="radio"
				aria-checked={mode === m.mode}
				class="mode"
				class:on={mode === m.mode}
				disabled={busy}
				onclick={() => setMode(m.mode)}><span class="wide-only">{m.label}</span><span class="phone-only">{m.short}</span></button
			>
		{/each}
	</div>

	<ul class="rows">
		{#each rows as r (r.id)}
			<li class="row" class:off={!r.on}>
				<label class="who">
					<input type="checkbox" bind:checked={r.on} onchange={() => toggle(r)} disabled={busy} />
					<Avatar userID={r.id} version={r.photo} name={r.label} size={26} />
					<span class="name">{r.label}</span>
				</label>
				{#if mode !== 'equal' && mode !== 'items' && r.on}
					<span class="value">
						{#if r.locked}
							<button
								type="button"
								class="lock"
								title="Ovaj iznos ste uneli; ostali dele ostatak. Kliknite da ga oslobodite."
								aria-label={`Oslobodi ${r.label}`}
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
							inputmode="decimal"
							aria-label={`${mode === 'percent' ? 'Procenat' : 'Iznos'} za ${r.label}`}
							disabled={busy}
						/>
						<span class="small muted">{unit}</span>
					</span>
				{/if}
				<span class="num part">
					{#if r.on && preview.has(r.id)}<Money amount={preview.get(r.id) ?? 0} currency={expense.currency} on={expense.issued_at} />{:else if r.on}—{/if}
				</span>
			</li>
		{/each}
	</ul>

	{#if mode === 'items'}
		<ItemAssign {expense} {ours} members={chosen} bind:choices {busy} />
	{:else if mode !== 'equal'}
		<p class="small muted">Kada promenite nečiji deo, on ostaje takav, a ostatak se jednako deli onima koje niste menjali.</p>
		<div class="spread left small">
			<span class:bad={readable && left !== 0} class="muted">
				{#if !readable}
					Upišite {mode === 'percent' ? 'procente' : 'iznose'} brojevima.
				{:else if left === 0}
					Sve je raspodeljeno.
				{:else if left > 0}
					Preostalo: {mode === 'percent' ? `${formatPercent(left)} %` : money(left, expense.currency)}
				{:else}
					Previše za {mode === 'percent' ? `${formatPercent(-left)} %` : money(-left, expense.currency)}
				{/if}
			</span>
			<button type="button" class="link" onclick={evenly} disabled={busy || chosen.length === 0}>Raspodeli jednako</button>
		</div>
	{/if}

	{#if chosen.length < 2}<p class="small muted">Izaberite bar dva člana.</p>{/if}
	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	<div class="actions">
		{#if expense.split}
			<button type="button" class="btn remove" disabled={busy} onclick={() => save('unsplit')}>Ukloni raspodelu</button>
		{/if}
		{#if steps.includes('own')}
			<button type="button" class="btn iconic" disabled={busy} onclick={() => (step = 'own')}><ArrowLeft size={16} aria-hidden="true" /> Nazad</button>
		{:else}
			<button type="button" class="btn" disabled={busy} onclick={onclose}>Otkaži</button>
		{/if}
		<button type="button" class="btn primary" disabled={!ok || busy} onclick={() => save('split')}>Sačuvaj</button>
	</div>
	{/if}
</Sheet>

<style>
	h2 {
		margin: 0;
		font-size: 1.125rem;
	}

	p {
		margin: 0;
	}

	/* The two steps, as tabs you can go back to. */
	.steps {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 8px;
	}

	.step {
		display: flex;
		align-items: center;
		gap: 10px;
		width: 100%;
		min-height: 44px;
		padding: 6px 12px;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: none;
		color: var(--muted);
		font: inherit;
		font-weight: 500;
		text-align: left;
		cursor: pointer;
	}

	.step:disabled {
		cursor: default;
		opacity: 0.6;
	}

	.step.on {
		border-color: color-mix(in srgb, var(--accent) 55%, transparent);
		background: var(--accent-soft, color-mix(in srgb, var(--accent) 12%, transparent));
		color: var(--text);
	}

	.n {
		flex: none;
		display: grid;
		place-items: center;
		width: 24px;
		height: 24px;
		border-radius: 50%;
		background: color-mix(in srgb, currentColor 14%, transparent);
		font-size: 0.8125rem;
	}

	.step.on .n {
		background: var(--accent);
		color: var(--on-accent, #fff);
	}

	.modes {
		display: grid;
		grid-auto-columns: 1fr;
		grid-auto-flow: column;
		gap: 4px;
		padding: 4px;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		margin-top: 4px;
	}

	.mode {
		min-height: 36px;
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

	.rows {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
	}

	.row {
		display: grid;
		grid-template-columns: 1fr auto auto;
		align-items: center;
		gap: 10px;
		min-height: 48px;
		border-bottom: 1px solid var(--border);
	}

	.row:last-child {
		border-bottom: 0;
	}

	.who {
		display: flex;
		align-items: center;
		gap: 10px;
		min-width: 0;
		cursor: pointer;
	}

	.who input {
		width: 18px;
		height: 18px;
		margin: 0;
		flex: none;
	}

	.name {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.off .name {
		color: var(--muted);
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

	.value input.locked {
		border-color: var(--accent);
	}

	.value input {
		width: 104px;
		min-height: 36px;
		text-align: right;
	}

	.part {
		min-width: 92px;
		text-align: right;
		font-weight: 600;
	}

	.left {
		gap: 8px;
		flex-wrap: wrap;
	}

	.bad {
		color: var(--danger);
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
		.actions {
			flex-direction: column-reverse;
		}

		.actions .btn {
			min-height: 46px;
		}

		.remove {
			margin-right: 0;
		}

		.part {
			min-width: 76px;
		}

		/* The name and part on one line, the value under them. */
		.row {
			grid-template-columns: 1fr auto;
			row-gap: 4px;
			padding: 8px 0;
		}

		.value {
			grid-row: 2;
			grid-column: 1 / -1;
			padding-left: 64px;
		}

		.value input {
			flex: 1;
			width: auto;
			min-width: 0;
		}
	}
</style>
