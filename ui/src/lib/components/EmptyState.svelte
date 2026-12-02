<script lang="ts">
	import type { Snippet } from 'svelte';

	let { title, children }: { title: string; children?: Snippet } = $props();
</script>

<div class="empty">
	<div class="icon" aria-hidden="true">🧾</div>
	<p class="title">{title}</p>
	{#if children}<div class="muted">{@render children()}</div>{/if}
</div>

<style>
	.empty {
		text-align: center;
		padding: 40px 16px;
	}

	.icon {
		font-size: 2.25rem;
	}

	.title {
		font-weight: 600;
		margin: 8px 0 4px;
	}
</style>
