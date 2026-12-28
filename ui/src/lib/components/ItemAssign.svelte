<script lang="ts">
	// Splitting a bill by items (SplitDialog's "Po stavkama"): who had each
	// of the household's lines. A line is shared by every member taking part
	// (Zajedno), one member's, or, when the household had several pieces of
	// it, divided by pieces. Lines people outside the household had all of
	// aren't here; of the others only the household's part is divided.
	import Minus from '@lucide/svelte/icons/minus';
	import Plus from '@lucide/svelte/icons/plus';
	import Avatar from '#lib/components/Avatar.svelte';
	import Picker from '#lib/components/Picker.svelte';
	import type { PickOption } from '#lib/picker.ts';
	import { money, moneyParts } from '#lib/format.ts';
	import { quantityText, splitName } from '#lib/itemName.ts';
	import { countable, householdLines } from '#lib/outside.ts';
	import { session } from '#lib/session.svelte.ts';
	import { amounts, lineAmounts, piecesDone, type LineChoice } from '#lib/split.ts';
	import type { Expense } from '#lib/types.ts';

	let {
		expense,
		ours,
		members,
		choices = $bindable(),
		busy = false
	}: {
		expense: Expense;
		/** How much of each line was the household's (step 1). */
		ours: Map<string, number>;
		/** The members taking part, as the dialog lists them. */
		members: { id: string; label: string; photo?: string }[];
		/** By item ID; a line not in it is shared. */
		choices: Record<string, LineChoice>;
		busy?: boolean;
	} = $props();

	const lines = $derived(householdLines(expense.items, ours));
	const ids = $derived(members.map((m) => m.id));
	// "Dušan" of "Dušan Mitrović (vi)".
	const first = (label: string) => label.replace(/ \(vi\)$/, '').split(' ')[0];

	const choiceOf = (id: string): LineChoice => choices[id] ?? { kind: 'shared' };

	function choose(id: string, c: LineChoice) {
		choices = { ...choices, [id]: c };
	}

	// By pieces, starting from whole ones spread as evenly as they go.
	function byPieces(id: string, quantity: number) {
		const each = amounts(quantity / 1000, ids.map(() => 1));
		choose(id, { kind: 'pieces', pieces: Object.fromEntries(ids.map((u, i) => [u, each[i] * 1000])) });
	}

	function step(id: string, user: string, by: number) {
		const c = choiceOf(id);
		if (c.kind !== 'pieces') return;
		choose(id, { kind: 'pieces', pieces: { ...c.pieces, [user]: Math.max(0, (c.pieces[user] ?? 0) + by) } });
	}

	// The dropdown's values: shared, a member ("u:" and their ID), or by pieces.
	const SHARED = 'shared';
	const PIECES = 'pieces';
	const valueOf = (c: LineChoice) => (c.kind === 'one' ? `u:${c.user}` : c.kind === 'pieces' ? PIECES : SHARED);
	const memberOptions = $derived<PickOption[]>(members.map((m) => ({ value: `u:${m.id}`, label: m.label, group: 'Član' })));
	function optionsFor(pieces: boolean): PickOption[] {
		return [
			{ value: SHARED, label: 'Zajedno (jednako)' },
			...memberOptions,
			...(pieces ? [{ value: PIECES, label: 'Po komadima', group: 'Podeli' }] : [])
		];
	}

	function pick(id: string, quantity: number, v: string) {
		if (v === PIECES) byPieces(id, quantity);
		else if (v.startsWith('u:')) choose(id, { kind: 'one', user: v.slice(2) });
		else choose(id, { kind: 'shared' });
	}

	function all(c: LineChoice) {
		choices = Object.fromEntries(lines.map((l) => [l.item.id, c]));
	}

	const me = $derived(ids.includes(session.userID ?? '') ? session.userID : null);
</script>

<!-- sheet-scroll: in a fitted Sheet only the list scrolls. -->
<div class="assign sheet-scroll">
	<div class="quick">
		<p class="small muted">Izaberite čija je koja stavka; „Zajedno” je deli jednako među izabranim članovima.</p>
		<button type="button" class="btn small" disabled={busy} onclick={() => all({ kind: 'shared' })}>Sve zajedno</button>
		{#if me}<button type="button" class="btn small" disabled={busy} onclick={() => all({ kind: 'one', user: me })}>Sve meni</button>{/if}
	</div>

	<ul class="lines">
		{#each lines as l (l.item.id)}
			{@const n = splitName(l.item.name)}
			{@const c = choiceOf(l.item.id)}
			{@const pieces = countable(l.quantity) && l.quantity >= 2000 && l.amount > 0}
			{@const left = c.kind === 'pieces' ? l.quantity - ids.reduce((s, u) => s + (c.pieces[u] ?? 0), 0) : 0}
			<li class="line" class:open={c.kind === 'pieces'}>
				<div class="what">
					<span class="name">{n.name}</span>
					<span class="small muted num">{quantityText(l.quantity, l.amount, expense.currency, n.unit)} · {money(l.amount, expense.currency)}</span>
				</div>
				<!-- On a wide screen the choices sit beside the name. -->
				<!-- A dropdown, so a household of many still fits on one line. -->
				<Picker
					class="whose"
					label={`Čije je ${n.name}`}
					title="Čija je stavka"
					subtitle={n.name}
					value={valueOf(c)}
					options={optionsFor(pieces)}
					disabled={busy}
					onchange={(v) => pick(l.item.id, l.quantity, v)}
				/>
				{#if c.kind === 'pieces'}
					{@const shares = lineAmounts(
						l.amount,
						members.map((m) => c.pieces[m.id] ?? 0)
					)}
					<!-- A cell per member, as many to a row as fit; how it adds up under them. -->
					<div class="pieces">
						{#each members as m, i (m.id)}
							{@const q = c.pieces[m.id] ?? 0}
							<div class="piece" class:none={q === 0}>
								<Avatar userID={m.id} version={m.photo} name={m.label} size={32} />
								<span class="who">
									<span class="who-name" title={m.label}>{first(m.label)}</span>
									<!-- The line above names the currency. -->
									<span class="small muted num share">{moneyParts(shares[i] ?? 0, expense.currency).number}</span>
								</span>
								<span class="stepper" role="group" aria-label={`Komada za ${m.label}`}>
									<button type="button" aria-label="Jedan manje" disabled={busy || q <= 0} onclick={() => step(l.item.id, m.id, -1000)}
										><Minus size={16} aria-hidden="true" /></button
									>
									<span class="count num">{q / 1000}</span>
									<button type="button" aria-label="Jedan više" disabled={busy || left <= 0} onclick={() => step(l.item.id, m.id, 1000)}
										><Plus size={16} aria-hidden="true" /></button
									>
								</span>
							</div>
						{/each}
						<span class="small left" class:bad={!piecesDone(c, l.quantity, ids)}>
							{left === 0 ? 'Svi komadi su raspodeljeni.' : left > 0 ? `Preostalo: ${left / 1000}` : `Previše za ${-left / 1000}`}
						</span>
					</div>
				{/if}
			</li>
		{/each}
	</ul>
</div>

<style>
	/* A column whose list takes what room is left, and scrolls past it. */
	.assign {
		display: flex;
		flex-direction: column;
		gap: 16px;
		min-height: 0;
	}

	/* The help, and beside it the shortcuts for every line. */
	.quick {
		flex: none;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
	}

	.quick p {
		flex: 1 1 260px;
		margin: 0 12px 0 0;
	}

	.lines {
		flex: 0 1 auto;
		min-height: 120px;
		overflow: hidden auto;
		list-style: none;
		margin: 0;
		padding: 0 4px 0 0;
		border-top: 1px solid var(--border);
		border-bottom: 1px solid var(--border);
	}

	/* The name on the left, who had it on the right; pieces under both. */
	.line {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: center;
		gap: 10px 28px;
		padding: 12px 4px;
		border-bottom: 1px solid var(--border);
	}

	.line:last-child {
		border-bottom: 0;
	}

	.what {
		display: grid;
		gap: 1px;
		min-width: 0;
	}

	.name {
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.what .num {
		flex: none;
		white-space: nowrap;
	}

	/* One width on every line, so they line up. */
	:global(.pk.whose) {
		width: 240px;
	}

	/* A cell per member, as many to a row as fit (one on a phone), and
	   under them how the pieces add up. */
	.pieces {
		grid-column: 1 / -1;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
		gap: 12px;
		padding: 14px;
		border-radius: var(--radius);
		background: color-mix(in srgb, var(--accent) 6%, transparent);
	}

	.piece {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) auto;
		align-items: center;
		gap: 14px;
		min-height: 64px;
		padding: 12px 14px 12px 16px;
		border-radius: calc(var(--radius) - 2px);
		background: var(--surface);
	}

	/* A member with none of it fades, but can still be given some. */
	.piece.none .who {
		opacity: 0.6;
	}

	.who {
		display: grid;
		gap: 3px;
		min-width: 0;
		line-height: 1.25;
	}

	.who-name,
	.share {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.who-name {
		font-weight: 500;
	}

	/* A slimmer counter in a member's cell. */
	.piece .stepper button {
		width: 32px;
		height: 32px;
	}

	.left {
		grid-column: 1 / -1;
		justify-self: end;
		padding: 4px 6px 0;
	}

	.stepper {
		display: inline-flex;
		align-items: center;
		gap: 2px;
		padding: 2px;
		border: 1px solid var(--border);
		border-radius: 999px;
	}

	.stepper button {
		display: grid;
		place-items: center;
		width: 34px;
		height: 34px;
		padding: 0;
		border: 0;
		border-radius: 50%;
		background: none;
		color: var(--text);
		cursor: pointer;
	}

	.stepper button:hover:not(:disabled) {
		background: var(--accent-soft, color-mix(in srgb, var(--accent) 14%, transparent));
	}

	.stepper button:disabled {
		color: var(--muted);
		opacity: 0.5;
		cursor: default;
	}

	.count {
		min-width: 2.2em;
		text-align: center;
	}

	.left {
		color: var(--muted);
	}

	.left.bad {
		color: var(--danger);
	}

	@media (max-width: 560px) {
		/* A phone scrolls the whole sheet: the list at full height. */
		.lines {
			min-height: 0;
			overflow: visible;
		}

		.line {
			grid-template-columns: minmax(0, 1fr);
			gap: 10px;
			padding: 12px 0;
		}

		:global(.pk.whose) {
			width: 100%;
		}

		.stepper button,
		.piece .stepper button {
			width: 40px;
			height: 40px;
		}
	}
</style>
