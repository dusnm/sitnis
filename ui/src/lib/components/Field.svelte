<script lang="ts">
	import type { Snippet } from 'svelte';
	import { fieldMessage } from '#lib/messages.ts';

	let { label, error, children }: { label: string; error?: string; children: Snippet } = $props();
</script>

<label class="field">
	<span>{label}</span>
	{@render children()}
	{#if fieldMessage(error)}<div class="error">{fieldMessage(error)}</div>{/if}
</label>
