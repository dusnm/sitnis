<script lang="ts">
	// A subscription's icon: its service's favicon once the server has it,
	// a globe while it is fetched or when it couldn't be (or doesn't load),
	// and the name's initial when it has no website.
	import Globe from '@lucide/svelte/icons/globe';
	import { initials } from '#lib/format.ts';
	import { iconURL } from '#lib/subscriptions.ts';
	import type { Subscription } from '#lib/types.ts';

	let { subscription: s, size = 32 }: { subscription: Subscription; size?: number } = $props();

	let src = $state<string | null>(null);
	let broken = $state(false);

	$effect(() => {
		const id = s.id;
		const v = s.icon_status === 'ready' ? s.icon_version : undefined;
		let current = true;
		src = null;
		broken = false;
		if (v) iconURL(id, v).then((u) => current && (src = u));
		return () => (current = false);
	});
</script>

<span
	class="sub-icon"
	class:image={src && !broken}
	style:width="{size}px"
	style:height="{size}px"
	style:font-size="{Math.round(size * 0.42)}px"
	style:padding={src && !broken ? `${Math.round(size * 0.12)}px` : undefined}
	aria-hidden="true"
>
	{#if src && !broken}
		<img {src} alt="" width={size} height={size} onerror={() => (broken = true)} />
	{:else if s.website}
		<Globe size={Math.round(size * 0.58)} />
	{:else}
		{initials(s.name || '?').slice(0, 1)}
	{/if}
</span>

<style>
	.sub-icon {
		display: inline-grid;
		place-items: center;
		flex: none;
		box-sizing: border-box;
		overflow: hidden;
		border-radius: 25%;
		background: var(--accent-soft);
		color: var(--accent-strong);
		font-weight: 700;
	}

	.sub-icon :global(svg) {
		color: var(--muted);
	}

	/* Favicons are drawn for a light page: a light tile keeps a dark one
	   (GitHub's) visible in the dark theme too. */
	.image {
		background: #f4f5f4;
		box-shadow: inset 0 0 0 1px rgb(0 0 0 / 0.08);
	}

	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: contain;
	}
</style>
