<script lang="ts">
	// One expense in a list (Troškovi, Početna): the shop's initial in the
	// colour of the receipt's main category (its group's without items),
	// with who added it on its corner in a shared household; the shop,
	// date and item count; the amount, and in a filtered list the part of
	// it that matches, or the member's part of a split bill; a badge for a
	// bill paid in installments. Goes in a <li> of a .list.
	import CalendarClock from '@lucide/svelte/icons/calendar-clock';
	import Split from '@lucide/svelte/icons/split';
	import { colorOf, groupColorOf } from '#lib/categories.svelte.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import Money from '#lib/components/Money.svelte';
	import { count, date } from '#lib/format.ts';
	import { addedByNote, memberName } from '#lib/members.ts';
	import { planBadge } from '#lib/plan.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Expense } from '#lib/types.ts';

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

	// The shop's first letter ("Lidl Srbija KD" → "L"), or of the
	// description for one entered by hand.
	const initial = $derived((e.merchant.trim().match(/\p{L}|\p{N}/u)?.[0] ?? '·').toLocaleUpperCase('sr-Latn'));
</script>

<a class="expense" href={`/expenses/${e.id}`}>
	<span class="shop" class:none={!color} aria-hidden="true" style:background={color}>
		{initial}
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
	</span>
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
		{#if e.portion !== undefined && e.portion !== e.total}
			<span class="num small muted matched" title="Deo raspodeljenog računa">
				<span>{member === session.userID ? 'vaš deo' : `deo: ${memberName(session.household, member)}`}</span>
				<Money amount={e.portion} currency={e.currency} on={e.issued_at} />
			</span>
		{/if}
	</span>
</a>

<style>
	.split :global(svg) {
		vertical-align: -2px;
	}

	.expense {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px var(--space);
		color: var(--text);
	}

	.expense:hover {
		background: var(--surface-2);
		text-decoration: none;
	}

	.shop {
		position: relative;
		flex: none;
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		border-radius: 50%;
		color: light-dark(#fff, var(--bg));
		font-weight: 700;
		font-size: 0.95rem;
	}

	.shop.none {
		background: var(--surface-2);
		color: var(--muted);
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

	/* On phones a converted amount's chip goes under it, leaving room for
	   the shop's name. */
	@media (max-width: 720px) {
		/* "od toga" over its amount, so the shop's name keeps its room. */
		.matched {
			display: grid;
			justify-items: end;
			gap: 0;
			font-size: 0.75rem;
		}

		.amount :global(.converted) {
			flex-direction: column;
			align-items: flex-end;
			gap: 2px;
		}
	}
</style>
