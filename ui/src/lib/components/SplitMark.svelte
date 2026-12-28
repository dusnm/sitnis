<script lang="ts">
	// Under an item line's amount, in a bill split by items: whose it is.
	// One member's shows their avatar and first name, a line shared by
	// everyone in the split "Zajedno", one by pieces each member's count;
	// the title says what each part comes to.
	import Users from '@lucide/svelte/icons/users';
	import Avatar from '#lib/components/Avatar.svelte';
	import { money } from '#lib/format.ts';
	import { memberName } from '#lib/members.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { SplitPart } from '#lib/types.ts';

	let { parts, members, currency }: { parts: SplitPart[]; members: string[]; currency: string } = $props();

	const h = $derived(session.household);
	const name = (id: string) => memberName(h, id);
	const photo = (id: string) => h?.members.find((m) => m.user_id === id)?.photo_version;
	const first = (id: string) => name(id).split(' ')[0];

	const equal = $derived(parts.every((p) => p.value === parts[0]?.value));
	const everyone = $derived(equal && parts.length === members.length && parts.length > 1);
	// Pieces as whole counts; equal weights of 1 among some members are one each.
	const counts = $derived(parts.map((p) => (p.value >= 1000 ? p.value / 1000 : p.value)));
	const title = $derived(parts.map((p) => `${name(p.user_id)}: ${money(p.amount, currency)}`).join(' · '));
</script>

{#if parts.length === 1}
	<span class="mark" {title}><Avatar userID={parts[0].user_id} version={photo(parts[0].user_id)} name={name(parts[0].user_id)} size={16} /> {first(parts[0].user_id)}</span>
{:else if everyone}
	<span class="mark" {title}><Users size={13} aria-hidden="true" /> Zajedno</span>
{:else if parts.length > 1}
	<span class="mark" {title}>
		{#each parts as p, i (p.user_id)}
			<span class="piece"><Avatar userID={p.user_id} version={photo(p.user_id)} name={name(p.user_id)} size={16} />{counts[i]}</span>
		{/each}
	</span>
{/if}

<style>
	.mark {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		font-size: 0.75rem;
		font-weight: 500;
		color: var(--muted);
		white-space: nowrap;
	}

	.piece {
		display: inline-flex;
		align-items: center;
		gap: 3px;
	}

	.piece + .piece {
		margin-left: 4px;
	}
</style>
