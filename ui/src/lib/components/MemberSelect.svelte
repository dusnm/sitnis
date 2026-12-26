<script lang="ts">
	import Picker from './Picker.svelte';
	import { memberChoices, shared } from '#lib/members.ts';
	import { session } from '#lib/session.svelte.ts';

	// Whose an expense is: you or another member of your household. In a
	// household of one there is no one else, so it shows nothing.
	let {
		value,
		onchange,
		disabled = false,
		label = 'Za koga'
	}: {
		/** The owner's user ID; empty for you. */
		value?: string;
		onchange: (userID: string) => void;
		disabled?: boolean;
		label?: string;
	} = $props();

	const choices = $derived(memberChoices(session.household, value));
	const selected = $derived(value || session.userID);
</script>

{#if shared(session.household)}
	<Picker class="member" {label} value={selected} options={choices.map((c) => ({ value: c.id, label: c.label }))} {disabled} {onchange} />
{/if}

<style>
	:global(.pk.member) {
		width: auto;
		min-height: 34px;
		padding: 4px 30px 4px 8px;
		font-size: 0.9rem;
		max-width: 260px;
	}
</style>
