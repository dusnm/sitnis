<script lang="ts">
	// A subscription in the Obaveze list: icon, name, period and next
	// charge, and what one charge costs; it opens the subscription.
	import Money from '#lib/components/Money.svelte';
	import SubscriptionIcon from '#lib/components/SubscriptionIcon.svelte';
	import { subscriptionLine } from '#lib/subscriptions.ts';
	import type { Subscription } from '#lib/types.ts';

	// Without its icon in a group, whose row shows it.
	let {
		subscription: s,
		today,
		muted = false,
		icon = true
	}: { subscription: Subscription; today: string; muted?: boolean; icon?: boolean } = $props();
</script>

<a class="row" href={`/obligations/subscriptions/${s.id}`}>
	{#if icon}<SubscriptionIcon subscription={s} />{/if}
	<span class="what">
		<span class="name">{s.name}</span>
		<span class="small muted">{subscriptionLine(s, today)}</span>
	</span>
	<span class="num amount" class:muted><Money amount={s.amount} currency={s.currency} /></span>
</a>

<style>
	.row {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px var(--space);
		color: var(--text);
	}

	.row:hover {
		background: var(--surface-2);
		text-decoration: none;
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

	.amount {
		font-weight: 600;
	}
</style>
