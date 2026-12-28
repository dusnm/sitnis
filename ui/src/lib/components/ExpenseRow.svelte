<script lang="ts">
	// One expense in a list (Troškovi, Početna), washed in the colour of
	// the receipt's main category (its group's without items): the shop's
	// logo, or its initial on that colour (ShopTile), with who added it
	// on its corner in a shared household; the shop,
	// date and item count; the amount, and in a filtered list the part of
	// it that matches, or the member's part of a split bill; a badge for a
	// bill paid in installments; when people outside the household had
	// part of it, what of it counts. In a column on the left, your star
	// (bookmark), which you set or take off right here. Goes in a <li>
	// of a .list.
	import Star from '@lucide/svelte/icons/star';
	import CalendarClock from '@lucide/svelte/icons/calendar-clock';
	import Split from '@lucide/svelte/icons/split';
	import Wallet from '@lucide/svelte/icons/wallet';
	import { own } from '#lib/outside.ts';
	import { colorOf, groupColorOf } from '#lib/categories.svelte.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import Money from '#lib/components/Money.svelte';
	import ShopTile from '#lib/components/ShopTile.svelte';
	import { count, date } from '#lib/format.ts';
	import { addedByNote, memberName } from '#lib/members.ts';
	import { planBadge } from '#lib/plan.ts';
	import { session } from '#lib/session.svelte.ts';
	import { del, put } from '#lib/api.ts';
	import { ask } from '#lib/dialog.svelte.ts';
	import { message } from '#lib/messages.ts';
	import { matches, skip, titled } from '#lib/shortcuts.ts';
	import type { Bookmark, Expense } from '#lib/types.ts';

	let {
		expense: e,
		shared = false,
		member = ''
	}: {
		expense: Expense;
		shared?: boolean;
		/** The member a list is filtered by, whose part of a split bill it shows. */
		member?: string;
	} = $props();

	// The receipt's main category: the one with the largest share of its
	// item totals; undefined when no item has one (or it is still loading).
	const main = $derived.by(() => {
		const sums = new Map<string, number>();
		for (const it of e.items) {
			if (it.category_id) sums.set(it.category_id, (sums.get(it.category_id) ?? 0) + Math.abs(it.total));
		}

		let best: string | undefined;
		let max = 0;
		for (const [id, sum] of sums) {
			if (sum > max) [best, max] = [id, sum];
		}

		return best;
	});

	// A receipt without items takes its group's colour.
	const color = $derived(main ? colorOf(main) : e.category_group_id ? groupColorOf(e.category_group_id) : undefined);

	// Your star as the list loaded it, until you change it here. A change
	// shows at once and goes back if the server refuses it.
	let mark = $derived<Bookmark | undefined>(e.bookmark);
	let busy = $state(false);

	async function toggle() {
		if (busy) return;
		const before = mark;
		busy = true;
		try {
			if (before) {
				mark = undefined;
				await del(`/expenses/${e.id}/bookmark`);
			} else {
				mark = { created_at: new Date().toISOString() };
				mark = (await put<Bookmark>(`/expenses/${e.id}/bookmark`)).data;
			}
		} catch (err) {
			mark = before;
			busy = false;
			const again = await ask({ title: 'Zvezdica nije sačuvana', message: message(err), confirm: 'Pokušaj ponovo', cancel: 'Zatvori' });
			if (again) await toggle();
			return;
		}
		busy = false;
	}

	// M or Ctrl+D (⌘D) stars the row you're on: the one with the focus (J/K or
	// Tab), or with none, the one under the pointer.
	let entry = $state<HTMLDivElement>();

	function shortcut(e: KeyboardEvent) {
		if (!entry || skip(e) || !matches(e, 'bookmark-row')) return;
		const focused = document.activeElement?.closest('.entry');
		if (focused ? focused !== entry : !entry.matches(':hover')) return;
		e.preventDefault();
		toggle();
	}

	const label = $derived(`${mark ? 'Ukloni zvezdicu' : 'Obeleži zvezdicom'}: ${e.merchant || 'račun'}`);
</script>

<svelte:window onkeydown={shortcut} />

<div class="entry" class:tinted={!!color} style:--cat={color} bind:this={entry}>
	<button class="star" class:on={!!mark} type="button" onclick={toggle} aria-pressed={!!mark} aria-label={label} title={titled(mark ? 'Ukloni obeleživač' : 'Obeleži', 'bookmark-row')}>
		<span class="ball"><Star size={18} fill={mark ? 'currentColor' : 'none'} strokeWidth={mark ? 1.5 : 1.75} aria-hidden="true" /></span>
	</button>
	<a class="expense" href={`/expenses/${e.id}`}>
	<ShopTile merchant={e.merchant} logo={e.logo} {color}>
		{#snippet badge()}
			{#if shared}
			<span class="who">
				<Avatar
					userID={e.owner_id}
					version={session.household?.members.find((m) => m.user_id === e.owner_id)?.photo_version}
					name={memberName(session.household, e.owner_id)}
					title={[memberName(session.household, e.owner_id), addedByNote(session.household, e)].filter(Boolean).join(', ')}
					size={18}
				/>
			</span>
			{/if}
		{/snippet}
	</ShopTile>
	<span class="what">
		<span class="merchant">{e.merchant || 'Račun se učitava…'}</span>
		<span class="small muted">
			<span class="nowrap">{date(e.issued_at)}</span>
			{#if e.items.length}<span class="nowrap">· {count(e.items.length, 'stavka', 'stavke', 'stavki')}</span>{:else if !e.invoice_number}<span class="nowrap">· stavke nedostaju</span>{/if}
			{#if !e.invoice_number}<span class="nowrap">· ručno</span>{/if}
			{#if e.split}<span class="nowrap split" title="Raspodeljen račun">· <Split size={13} aria-hidden="true" /> raspodeljen</span>{/if}
			{#if e.plan}<span class="nowrap split" title="Plaćeno na rate: plaćene od ukupno">· <CalendarClock size={13} aria-hidden="true" /> {planBadge(e.plan)}</span>{/if}
		</span>
	</span>
	<span class="amounts">
		<span class="num amount" class:refund={e.total < 0}><Money amount={e.total} currency={e.currency} on={e.issued_at} /></span>
		{#if e.matched_total !== undefined && e.matched_total !== e.total}
			<span class="num small muted matched" title="Stavke ovog računa koje odgovaraju filterima">
				<span>od toga</span>
				<Money amount={e.matched_total} currency={e.currency} on={e.issued_at} />
			</span>
		{/if}
		{#if e.outside && e.portion === undefined && e.matched_total === undefined}
			<span class="num small counted" title="Deo računa su platili drugi; u potrošnju i budžet ulazi samo ovo">
				<Wallet size={12} aria-hidden="true" />
				<span>u budžet</span>
				<Money amount={own(e)} currency={e.currency} on={e.issued_at} />
			</span>
		{/if}
		{#if e.portion !== undefined && e.portion !== e.total}
			<span class="num small muted matched" title="Deo raspodeljenog računa">
				<span>{member === session.userID ? 'vaš deo' : `deo: ${memberName(session.household, member)}`}</span>
				<Money amount={e.portion} currency={e.currency} on={e.issued_at} />
			</span>
		{/if}
		</span>
	</a>
</div>

<style>
	.split :global(svg) {
		vertical-align: -2px;
	}

	/* The star's column, then the link to the expense. Not "row": that's
	   a global class with its own gap and wrapping. */
	.entry {
		display: flex;
		align-items: stretch;
	}

	.entry:hover {
		background: var(--surface-2);
	}

	/* The receipt's category as a wash of its colour over the row: faint,
	   a little more on hover, a touch stronger in the dark theme, where
	   colours read weaker. */
	.entry.tinted {
		background: light-dark(color-mix(in srgb, var(--cat) 7%, var(--surface)), color-mix(in srgb, var(--cat) 11%, var(--surface)));
	}

	.entry.tinted:hover {
		background: light-dark(color-mix(in srgb, var(--cat) 12%, var(--surface)), color-mix(in srgb, var(--cat) 17%, var(--surface)));
	}

	/* A tap target the row's full height, the star centred in it: an
	   outline you can tap, gold and filled once it's yours. */
	.star {
		flex: none;
		display: grid;
		place-items: center;
		/* The same room on both sides of the star, from the card's edge
		   and to the shop's initial. */
		padding: 0 14px;
		border: 0;
		background: none;
		color: var(--muted);
		opacity: 0.35;
		cursor: pointer;
		transition:
			color 0.15s,
			opacity 0.15s,
			transform 0.15s;
	}

	.star:hover,
	.star:focus-visible {
		opacity: 1;
		color: var(--star);
	}

	.star:active .ball {
		transform: scale(0.85);
	}

	/* A plain star, as in a mail app: a faint outline to tap, a filled
	   gold one once it's yours. No circle: beside the shop's round logo,
	   a second circle read as clutter. */
	.ball {
		display: grid;
		place-items: center;
		width: 24px;
		height: 24px;
		border-radius: 50%;
		transition: transform 0.15s;
	}

	.star.on {
		opacity: 1;
	}

	.star.on {
		color: var(--star);
	}

	/* Drawn for smooth edges, not crisp pixels: at this size a star's
	   points and slopes otherwise come out stepped. */
	.ball :global(svg) {
		display: block;
		shape-rendering: geometricPrecision;
	}

	.expense {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 10px var(--space) 10px 0;
		color: var(--text);
	}

	.expense:hover {
		text-decoration: none;
	}

	/* The row you're on with the keyboard (J/K, Tab): marked as a whole,
	   the star's column too. */
	.expense:focus-visible {
		outline: none;
	}

	.entry:has(> .expense:focus-visible),
	.entry.tinted:has(> .expense:focus-visible) {
		background: var(--surface-2);
		box-shadow: inset 0 0 0 2px var(--accent);
		/* Rounded as the list's card, inside its border: square, the ring's
		   corners on the first and last row were cut off by the card's. */
		border-radius: calc(var(--radius) - 1px);
	}

	.star:focus-visible {
		outline: none;
	}

	.star:focus-visible .ball {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}

	.who {
		position: absolute;
		right: -4px;
		bottom: -4px;
		display: grid;
		border-radius: 50%;
		box-shadow: 0 0 0 2px var(--surface);
	}

	.what {
		display: grid;
		gap: 2px;
		flex: 1;
		min-width: 0;
	}

	/* The date line: one line, as the shop's name, cut short with an
	   ellipsis rather than wrapped, so every row is as tall as the next. */
	.what > .muted {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.merchant {
		font-weight: 550;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.amounts {
		display: grid;
		justify-items: end;
		gap: 2px;
	}

	.amount {
		font-weight: 600;
	}

	.matched {
		display: inline-flex;
		gap: 0.3em;
		white-space: nowrap;
	}

	.refund {
		color: var(--accent);
	}

	.counted {
		display: inline-flex;
		align-items: center;
		gap: 0.3em;
		white-space: nowrap;
		color: var(--accent);
	}

	/* On phones a converted amount's chip goes under it, leaving room for
	   the shop's name. */
	@media (max-width: 720px) {
		/* A narrower star column, so the shop and date keep their room;
		   the tap target stays the row's full height. */
		.star {
			padding: 0 8px;
		}

		.expense {
			gap: 10px;
		}

		/* "od toga" beside its amount, smaller, on the one line under the
		   total: stacked, it made the row taller than the others. */
		.matched,
		.counted {
			font-size: 0.75rem;
		}

		.amount :global(.converted) {
			flex-direction: column;
			align-items: flex-end;
			gap: 2px;
		}
	}
</style>
