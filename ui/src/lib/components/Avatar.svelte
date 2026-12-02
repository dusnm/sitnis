<script lang="ts">
	import { photoURL } from '#lib/avatars.ts';
	import { initials } from '#lib/format.ts';

	let {
		userID,
		version,
		name,
		size = 28,
		title
	}: { userID?: string; version?: string; name: string; size?: number; title?: string } = $props();

	let src = $state<string | null>(null);

	$effect(() => {
		const id = userID;
		const v = version;
		let current = true;
		src = null;
		if (id && v) photoURL(id, v).then((u) => current && (src = u));
		return () => (current = false);
	});
</script>

<span class="avatar" style:width="{size}px" style:height="{size}px" style:font-size="{Math.round(size * 0.38)}px" {title}>
	{#if src}
		<img {src} alt="" width={size} height={size} />
	{:else}
		{initials(name || '?')}
	{/if}
</span>

<style>
	.avatar {
		overflow: hidden;
	}

	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
</style>
