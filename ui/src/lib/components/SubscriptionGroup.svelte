<script lang="ts">
	// Subscriptions for one site (lib/subscriptions.ts groupBySite) as one
	// row: the site's icon and name, how many and the next charge, and
	// what they cost a month together; it opens to list them.
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Money from '#lib/components/Money.svelte';
	import SubscriptionIcon from '#lib/components/SubscriptionIcon.svelte';
	import SubscriptionRow from '#lib/components/SubscriptionRow.svelte';
	import { groupLine, type SubscriptionGroup } from '#lib/subscriptions.ts';

	let { group: g, today, muted = false }: { group: SubscriptionGroup; today: string; muted?: boolean } = $props();

	let open = $state(false);
	// The icon of the first that has one.
	const iconOf = $derived(g.members.find((m) => m.icon_status === 'ready') ?? g.members[0]!);
	const id = $props.id();
</script>

<button type="button" class="row" aria-expanded={open} aria-controls={id} onclick={() => (open = !open)}>
	<SubscriptionIcon subscription={iconOf} />
	<span class="what">
		<span class="name">{g.title}</span>
		<span class="small muted">{groupLine(g, today)}</span>
	</span>
	<span class="amounts">
		<!-- One line a currency: what each costs a month. -->
		{#each g.monthly as m (m.currency)}
			<span class="num amount" class:muted><Money amount={m.amount} currency={m.currency} /></span>
		{/each}
		<span class="small muted">mesečno</span>
	</span>
	<span class="chevron" class:open aria-hidden="true"><ChevronRight size={18} /></span>
</button>

{#if open}
	<ul class="members" {id}>
		{#each g.members as s (s.id)}
			<li><SubscriptionRow subscription={s} {today} {muted} icon={false} /></li>
		{/each}
	</ul>
{/if}

<style>
	.row {
		display: flex;
		align-items: center;
		gap: 12px;
		width: 100%;
		padding: 12px var(--space);
		border: 0;
		background: none;
		color: var(--text);
		font: inherit;
		text-align: left;
		cursor: pointer;
	}

	.row:hover {
		background: var(--surface-2);
	}

	.what {
		display: grid;
		gap: 2px;
		flex: 1;
		min-width: 0;
	}

	.name {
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

	.chevron {
		display: grid;
		color: var(--muted);
		transition: rotate 0.15s;
	}

	.chevron.open {
		rotate: 90deg;
	}

	/* The members, without icons, their names under the group's name
	   (the icon's 32px and the 12px gap). */
	.members {
		list-style: none;
		margin: 0;
		padding: 0 0 4px 44px;
		background: color-mix(in srgb, var(--surface-2) 45%, transparent);
	}

	.members > li + li {
		border-top: 1px solid var(--border);
	}
</style>
