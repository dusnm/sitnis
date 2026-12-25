<script lang="ts">
	// Splits a bill among household members: equally, by percentages or by
	// amounts. Each member's part counts as their spending; the owner's is
	// what the others' leave, so the owner may also leave themself out.
	// Typing a member's value locks it and spreads the rest evenly over the
	// members not yet changed (see rebalance in split.ts).
	import Lock from '@lucide/svelte/icons/lock';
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
		formatPercent,
		parsePercent,
		rebalance,
		remaining,
		splitModes,
		splitOrder,
		valid,
		weights,
		PERCENT_TOTAL
	} from '#lib/split.ts';
	import type { Expense, SplitMode } from '#lib/types.ts';

	let {
		open,
		expense,
		onclose,
		onsaved
	}: {
		open: boolean;
		expense: Expense;
		onclose: () => void;
		/** The expense as stored after a save or removal. */
		onsaved: (e: Expense) => void;
	} = $props();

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
	let rows = $state<Row[]>([]);
	let busy = $state(false);
	let error = $state('');

	const fmt = (minor: number) => (minor / 100).toFixed(2).replace('.', ',');

	// Fresh rows each time it opens: the split as stored, or everyone equally.
	function reset() {
		const h = session.household;
		const parts = new Map((expense.split?.parts ?? []).map((p) => [p.user_id, p]));
		mode = expense.split?.mode ?? 'equal';
		error = '';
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

	// Each chosen row's value for the mode; null where it can't be read.
	function valueOf(r: Row): number | null {
		if (mode === 'equal') return 1;
		return mode === 'percent' ? parsePercent(r.text) : parseMoney(r.text);
	}

	const values = $derived(chosen.map(valueOf));
	const readable = $derived(values.every((v) => v !== null));
	const nums = $derived(values.map((v) => v ?? 0));
	const left = $derived(remaining(mode, expense.total, nums));
	const ok = $derived(readable && valid(mode, expense.total, nums));

	// What each member's part comes to, spread as the server will.
	const preview = $derived.by(() => {
		const out = new Map<string, number>();
		if (!readable || nums.some((v) => v <= 0)) return out;
		const ids = splitOrder(
			expense.owner_id,
			chosen.map((r) => r.id)
		);
		const byID = new Map(chosen.map((r, i) => [r.id, nums[i]]));
		const parts = amounts(
			expense.total,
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
		if (mode === 'equal') return;
		const rs = chosen;
		const r = rebalance(
			mode === 'percent' ? PERCENT_TOTAL : expense.total,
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
		if (m !== 'equal') evenly();
	}

	async function save() {
		if (!ok || busy) return;
		busy = true;
		error = '';
		try {
			const { data } = await put<Expense>(`/expenses/${expense.id}/split`, {
				mode,
				parts: chosen.map((r, i) => ({ user_id: r.id, value: mode === 'equal' ? 1 : nums[i] }))
			});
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
			await del(`/expenses/${expense.id}/split`);
			onsaved({ ...expense, split: undefined });
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	const unit = $derived(mode === 'percent' ? '%' : expense.currency);
</script>

<Sheet {open} {onclose} labelledby="split-title" describedby="split-help" width={480}>
	<h2 id="split-title">Raspodeli račun</h2>
	<p id="split-help" class="small muted">
		Deo svakog člana računa se kao njegov trošak. Ukupno za domaćinstvo ostaje <Money
			amount={expense.total}
			currency={expense.currency}
			on={expense.issued_at}
		/>.
	</p>

	<div class="modes" role="radiogroup" aria-label="Kako se raspodeljuje">
		{#each splitModes as m (m.mode)}
			<button
				type="button"
				role="radio"
				aria-checked={mode === m.mode}
				class="mode"
				class:on={mode === m.mode}
				disabled={busy}
				onclick={() => setMode(m.mode)}>{m.label}</button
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
				{#if mode !== 'equal' && r.on}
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

	{#if mode !== 'equal'}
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
			<button type="button" class="btn remove" disabled={busy} onclick={remove}>Ukloni raspodelu</button>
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
		grid-template-columns: repeat(3, 1fr);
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
