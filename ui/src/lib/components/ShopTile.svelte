<script lang="ts">
	// A shop in a list: its logo on a white disc, for the shops on the
	// price lists and subscriptions' charges (the subscription's icon);
	// for the others, its initial on the colour of the receipt's
	// category. Who added the
	// expense can sit on its corner (badge). Logos stay on white in a dark
	// theme too: they are drawn for it.
	import type { Snippet } from 'svelte';
	import { logoURL } from '#lib/shopLogos.ts';
	import type { ShopLogo } from '#lib/types.ts';

	let {
		merchant,
		logo,
		color,
		size = 36,
		badge
	}: {
		merchant: string;
		logo?: ShopLogo;
		/** The category's colour; none for a receipt without one. */
		color?: string;
		size?: number;
		badge?: Snippet;
	} = $props();

	// The shop's first letter ("Lidl Srbija KD" → "L"), or of the
	// description for one entered by hand.
	const initial = $derived((merchant.trim().match(/\p{L}|\p{N}/u)?.[0] ?? '·').toLocaleUpperCase('sr-Latn'));

	let src = $state<string | null>(null);
	let broken = $state(false);

	$effect(() => {
		const l = logo;
		let current = true;
		src = null;
		broken = false;
		if (l) logoURL(l).then((u) => current && (src = u));
		return () => (current = false);
	});

	const shown = $derived(!!src && !broken);

	// A wide logo (a wordmark) stays inside the circle; a squarer one fills
	// it, the circle cutting off its corners. Logos are stored square with
	// the margins transparent, so the shape is measured from the pixels.
	let wide = $state(false);

	function measure(e: Event) {
		const img = e.currentTarget as HTMLImageElement;
		const n = 32;
		const ctx = Object.assign(document.createElement('canvas'), { width: n, height: n }).getContext('2d', { willReadFrequently: true });
		if (!ctx) return;

		ctx.drawImage(img, 0, 0, n, n);
		const { data } = ctx.getImageData(0, 0, n, n);
		let top = n,
			bottom = -1;
		for (let y = 0; y < n; y++) {
			for (let x = 0; x < n; x++) {
				if (data[(y * n + x) * 4 + 3] > 16) {
					top = Math.min(top, y);
					bottom = y;
					break;
				}
			}
		}

		wide = bottom >= top && (bottom - top + 1) / n < 0.6;
	}
</script>

<span
	class="tile"
	class:logo={shown}
	class:none={!color}
	style:--size="{size}px"
	style:background={shown ? undefined : color}
	aria-hidden="true"
>
	{#if shown}
		<span class="disc" class:wide><img src={src!} alt="" onload={measure} onerror={() => (broken = true)} /></span>
	{:else}
		{initial}
	{/if}
	{@render badge?.()}
</span>

<style>
	.tile {
		position: relative;
		flex: none;
		display: grid;
		place-items: center;
		width: var(--size);
		height: var(--size);
		border-radius: 50%;
		color: light-dark(#fff, var(--bg));
		font-weight: 700;
		font-size: calc(var(--size) * 0.42);
	}

	.tile.none {
		background: var(--surface-2);
		color: var(--muted);
	}

	/* The logo on a white disc, which clips it (not the badge on its
	   corner). A white ring inside, over the logo, gives every logo the
	   same clean edge: one coloured to its own edge (an app icon) would
	   otherwise show that edge and the white under it as a ragged rim. */
	.disc {
		position: relative;
		display: grid;
		place-items: center;
		width: 100%;
		height: 100%;
		overflow: hidden;
		border-radius: 50%;
		background: #fff;
	}

	img {
		width: 100%;
		height: 100%;
		object-fit: contain;
	}

	.wide img {
		width: 86%;
		height: 86%;
	}

	.disc::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: 50%;
		box-shadow: inset 0 0 0 2px #fff;
		pointer-events: none;
	}
</style>
