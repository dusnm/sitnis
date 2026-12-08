<script lang="ts">
	import type { Snippet } from 'svelte';
	import Receipt from '@lucide/svelte/icons/receipt';

	let {
		title,
		icon: Icon = Receipt,
		children
	}: { title: string; icon?: typeof Receipt; children?: Snippet } = $props();
</script>

<div class="empty">
	<div class="icon" aria-hidden="true"><Icon size={36} strokeWidth={1.5} /></div>
	<p class="title">{title}</p>
	{#if children}<div class="muted">{@render children()}</div>{/if}
</div>

<style>
	.empty {
		text-align: center;
		padding: 40px 16px;
	}

	.icon {
		display: flex;
		justify-content: center;
		color: var(--muted);
	}

	.title {
		font-weight: 600;
		margin: 12px 0 4px;
	}
</style>
