<script lang="ts">
	// The first step of dividing a bill (SplitDialog): what of it was the
	// household's, when people outside it (friends at a bar) had the rest
	// and paid it back. Of each line how much was yours, or for a bill
	// without items what they gave back. Their part isn't spending; every
	// line keeps its category.
	import Minus from '@lucide/svelte/icons/minus';
	import Plus from '@lucide/svelte/icons/plus';
	import Money from '#lib/components/Money.svelte';
	import { money } from '#lib/format.ts';
	import { quantityText, splitName } from '#lib/itemName.ts';
	import { countable, outsideLine, outsideOf } from '#lib/outside.ts';
	import type { Expense } from '#lib/types.ts';

	let {
		expense,
		ours = $bindable(),
		typed = $bindable(),
		busy = false
	}: {
		expense: Expense;
		/** How much of each line was yours, by item ID, in thousandths. */
		ours: Map<string, number>;
		/** For a bill without items: what the others gave back, as typed. */
		typed: string;
		busy?: boolean;
	} = $props();

	const withItems = $derived(expense.items.length > 0);
	const others = $derived(outsideOf(expense, ours, typed));
	const yours = $derived(expense.total - (others ?? 0));

	function set(id: string, q: number) {
		const next = new Map(ours);
		next.set(id, q);
		ours = next;
	}

	// Back to all of it yours.
	function all() {
		ours = new Map(expense.items.map((it) => [it.id, it.quantity_milli]));
	}
</script>

<!-- sheet-scroll: in a fitted Sheet the dialog stays on screen and only the list scrolls. -->
<div class="own" class:sheet-scroll={withItems}>
	<div class="head">
		<p class="small muted">
			{#if withItems}
				Označite koliko je od svake stavke bilo vaše. Ostatak su platili drugi: stavke ostaju na računu sa svojim kategorijama,
				ali se ne računaju u potrošnju ni budžet.
			{:else}
				Ako su vam drugi vratili deo ovog računa, upišite koliko. Taj deo se ne računa u potrošnju ni budžet.
			{/if}
		</p>
		{#if withItems}
			<button type="button" class="btn small primary" disabled={busy || others === 0} onclick={all}>Sve je bilo naše</button>
		{/if}
	</div>

	{#if withItems}
		<ul class="rows">
			<!-- The columns' names; each control names its line itself. -->
			<li class="row header small muted" aria-hidden="true">
				<span>Stavka</span>
				<span class="h-count">Vaših komada</span>
				<span class="h-part">U budžet</span>
			</li>
			{#each expense.items as it (it.id)}
				{@const n = splitName(it.name)}
				{@const mine = ours.get(it.id) ?? 0}
				{@const part = it.total - outsideLine(it.total, it.quantity_milli, it.quantity_milli - mine)}
				<!-- Counted by pieces; weighed goods (and discounts) count as one, all of it or none. -->
				{@const whole = !countable(it.quantity_milli) || it.total <= 0}
				{@const step = whole ? it.quantity_milli : 1000}
				{@const of = whole ? 1 : it.quantity_milli / 1000}
				{@const count = whole ? (mine > 0 ? 1 : 0) : mine / 1000}
				<li class="row" class:theirs={mine === 0}>
					<div class="what">
						<div class="name">{n.name}</div>
						<div class="small muted num">{quantityText(it.quantity_milli, it.total, expense.currency, n.unit)} · ukupno {money(it.total, expense.currency)}</div>
					</div>
					<div class="stepper" role="group" aria-label={`Koliko je od ${n.name} bilo vaše`}>
						<button type="button" aria-label="Jedan manje" disabled={busy || mine <= 0} onclick={() => set(it.id, Math.max(0, mine - step))}
							><Minus size={16} aria-hidden="true" /></button
						>
						<span class="count num" aria-live="polite">{count} od {of}</span>
						<button
							type="button"
							aria-label="Jedan više"
							disabled={busy || mine >= it.quantity_milli}
							onclick={() => set(it.id, Math.min(it.quantity_milli, mine + step))}><Plus size={16} aria-hidden="true" /></button
						>
					</div>
					<span class="num part" class:none={part === 0}>{money(part, expense.currency)}</span>
				</li>
			{/each}
		</ul>
	{:else}
		<label class="amount">
			<span>Vratili su vam</span>
			<span class="field">
				<input bind:value={typed} inputmode="decimal" placeholder="0,00" disabled={busy} />
				<span class="small muted">{expense.currency}</span>
			</span>
		</label>
	{/if}

	<div class="sum">
		<div>
			<span class="small muted">U potrošnju i budžet</span>
			<strong class="num"><Money amount={yours} currency={expense.currency} on={expense.issued_at} /></strong>
		</div>
		<div class="theirs-sum">
			<span class="small muted">Platili drugi</span>
			<span class="num">{money(others ?? 0, expense.currency)}</span>
		</div>
	</div>

	{#if others === null}<p class="small bad">Upišite iznos brojevima.</p>{/if}
	{#if others !== null && yours <= 0}
		{#if withItems && [...ours.values()].every((q) => q === 0)}
			<p class="small muted">Označite svoje stavke ili izaberite „Sve je bilo naše”.</p>
		{:else}
			<p class="small bad">Bar nešto od računa mora biti vaše.</p>
		{/if}
	{/if}
</div>

<style>
	/* A column whose list takes what room is left, and scrolls past it. */
	.own {
		display: flex;
		flex-direction: column;
		gap: 18px;
		min-height: 0;
	}

	.own > :global(*) {
		flex: none;
	}

	p {
		margin: 0;
	}

	/* The help, and beside it the way back to all of it yours. */
	.head {
		display: flex;
		align-items: center;
		gap: 20px;
	}

	.head .btn {
		flex: none;
	}

	/* A block, not a grid: in a grid of fixed height the rows would
	   shrink into each other. */
	.own > .rows {
		flex: 0 1 auto;
		list-style: none;
		margin: 0;
		padding: 0 4px 0 0;
		min-height: 120px;
		overflow: hidden auto;
		border-top: 1px solid var(--border);
		border-bottom: 1px solid var(--border);
	}

	.row:last-child {
		border-bottom: 0;
	}

	.row {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 170px 140px;
		align-items: center;
		gap: 28px;
		min-height: 60px;
		padding: 10px 4px;
		border-bottom: 1px solid var(--border);
	}

	.what {
		min-width: 0;
	}

	.name {
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.what .small {
		margin-top: 1px;
	}

	/* A line that was all theirs fades: it stays, but doesn't count. */
	.theirs .name {
		color: var(--muted);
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
		width: 30px;
		height: 30px;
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
		min-width: 4.6em;
		text-align: center;
		font-size: 0.9375rem;
		white-space: nowrap;
	}

	/* Each in its column on every row, whether or not the line has a counter. */
	.stepper {
		grid-column: 2;
		justify-self: start;
	}

	.part {
		grid-column: 3;
	}

	/* Above the list and in step with its columns; stays while it scrolls. */
	.row.header {
		position: sticky;
		top: 0;
		z-index: 1;
		min-height: 0;
		padding-block: 10px;
		background: var(--surface);
		font-weight: 500;
	}

	.h-part {
		grid-column: 3;
		text-align: right;
	}

	.part {
		text-align: right;
		font-weight: 600;
	}

	.part.none {
		color: var(--muted);
		font-weight: 400;
	}

	.amount {
		display: grid;
		gap: 8px;
	}

	.field {
		display: flex;
		align-items: center;
		gap: 8px;
	}

	.field input {
		width: 180px;
		text-align: right;
	}

	.sum {
		display: flex;
		justify-content: space-between;
		align-items: flex-end;
		flex-wrap: wrap;
		gap: 8px 24px;
		padding: 16px 22px;
		border-radius: var(--radius);
		background: var(--accent-soft, color-mix(in srgb, var(--accent) 12%, transparent));
	}

	/* Each total on one line beside its label. */
	.sum > div {
		display: flex;
		align-items: baseline;
		gap: 12px;
	}

	.sum strong {
		font-size: 1.125rem;
	}

	.theirs-sum {
		text-align: right;
	}

	.bad {
		color: var(--danger);
	}

	@media (max-width: 560px) {
		/* A phone scrolls the whole sheet: the list at full height. */
		.own > .rows {
			min-height: 0;
			overflow: visible;
		}

		.head {
			flex-direction: column;
			align-items: flex-start;
			gap: 12px;
		}

		/* The name with its part, the counter under them. */
		.row {
			grid-template-columns: minmax(0, 1fr) auto;
			column-gap: 14px;
			row-gap: 8px;
			min-height: 48px;
			padding: 10px 2px;
		}

		.what {
			grid-row: 1;
			grid-column: 1;
		}

		/* "1,558 kg × 219,99 · ukupno 342,74" wraps rather than run under the part. */
		.what .small {
			white-space: normal;
		}

		.part {
			grid-row: 1;
			grid-column: 2;
		}

		.stepper {
			grid-row: 2;
			grid-column: 1;
		}

		/* The labels belong to columns a phone doesn't have. */
		.row.header {
			display: none;
		}

		.stepper button {
			width: 40px;
			height: 40px;
		}

		/* What counts on top, what others paid as one line under it. */
		.sum {
			display: grid;
			justify-content: stretch;
			gap: 12px;
		}

		.sum > .theirs-sum {
			display: flex;
			justify-content: space-between;
			align-items: baseline;
			padding-top: 12px;
			border-top: 1px solid color-mix(in srgb, var(--accent) 22%, transparent);
			text-align: left;
		}

	}
</style>
