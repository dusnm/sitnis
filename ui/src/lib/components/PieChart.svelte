<script lang="ts">
	// Shares of a whole as a pie, largest first from the top, clockwise.
	// Each slice links where its legend row does; hovering one shows its
	// name, amount and share. Decorative for screen readers: the page's
	// legend gives the same numbers.
	interface Slice {
		key: string;
		label: string;
		/** Share of the whole, 0 to 1. */
		share: number;
		/** Formatted amount and percentage. */
		text: string;
		percent: number;
		color: string;
		href: string;
	}

	let { slices }: { slices: Slice[] } = $props();

	const R = 1;
	const point = (turn: number) => [R * Math.sin(turn * 2 * Math.PI), -R * Math.cos(turn * 2 * Math.PI)];

	// Each slice's path, from where the previous one ended.
	const paths = $derived.by(() => {
		let from = 0;
		return slices.map((s) => {
			const to = from + s.share;
			const [x1, y1] = point(from);
			const [x2, y2] = point(to);
			const large = s.share > 0.5 ? 1 : 0;
			from = to;
			return { slice: s, d: `M0 0 L${x1} ${y1} A${R} ${R} 0 ${large} 1 ${x2} ${y2} Z` };
		});
	});

	let hovered = $state<string | null>(null);
	let at = $state<[number, number]>([0, 0]);
	let box = $state<HTMLElement>();
	const current = $derived(slices.find((s) => s.key === hovered));

	// By touch, the first tap on a slice shows its card and the second
	// follows its link; a tap anywhere else hides the card.
	let touch = false;
	let shownByTap = $state<string | null>(null);

	function down(e: PointerEvent, key: string) {
		touch = e.pointerType !== 'mouse';
		if (touch) move(e, key);
	}

	function click(e: MouseEvent, key: string) {
		if (!touch) return;
		if (shownByTap !== key) {
			e.preventDefault();
			shownByTap = key;
		}
	}

	function outside(e: PointerEvent) {
		if (hovered !== null && box && !box.contains(e.target as Node)) {
			hovered = null;
			shownByTap = null;
		}
	}

	function move(e: PointerEvent, key: string) {
		hovered = key;
		const r = box?.getBoundingClientRect();
		if (r) at = [e.clientX - r.left, e.clientY - r.top];
	}
</script>

<svelte:document onpointerdown={outside} />

<div class="pie" bind:this={box} aria-hidden="true">
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<svg viewBox="-1.04 -1.04 2.08 2.08" onpointerleave={(e) => e.pointerType === 'mouse' && (hovered = null)}>
		{#if slices.length === 1}
			<a href={slices[0].href} tabindex="-1" aria-label={slices[0].label} onpointermove={(e) => e.pointerType === 'mouse' && move(e, slices[0].key)} onpointerdown={(e) => down(e, slices[0].key)} onclick={(e) => click(e, slices[0].key)}>
				<circle r={R} fill={slices[0].color} class:on={hovered === slices[0].key} />
			</a>
		{:else}
			{#each paths as p (p.slice.key)}
				<a href={p.slice.href} tabindex="-1" aria-label={p.slice.label} onpointermove={(e) => e.pointerType === 'mouse' && move(e, p.slice.key)} onpointerdown={(e) => down(e, p.slice.key)} onclick={(e) => click(e, p.slice.key)}>
					<path d={p.d} fill={p.slice.color} class:on={hovered === p.slice.key} />
				</a>
			{/each}
		{/if}
	</svg>
	{#if current}
		<div class="tip" style:left="{at[0]}px" style:top="{at[1]}px">
			<span class="when">{current.label}</span>
			<span class="num">{current.text}</span>
		</div>
	{/if}
</div>

<style>
	.pie {
		position: relative;
		width: 100%;
		max-width: 180px;
		aspect-ratio: 1;
	}

	svg {
		display: block;
		width: 100%;
		height: 100%;
		overflow: visible;
	}

	path,
	circle {
		stroke: var(--surface);
		stroke-width: 0.02;
		stroke-linejoin: round;
		transition: transform 120ms ease;
	}

	path.on,
	circle.on {
		transform: scale(1.04);
		filter: brightness(1.08);
	}

	/* As BarChart's: the slice's name, amount and share, by the pointer. */
	.tip {
		position: absolute;
		z-index: 5;
		display: grid;
		gap: 2px;
		padding: 6px 10px;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--surface);
		box-shadow: var(--shadow);
		transform: translate(-50%, calc(-100% - 12px));
		white-space: nowrap;
		pointer-events: none;
	}

	.when {
		color: var(--muted);
		font-size: 0.75rem;
	}

	.tip .num {
		font-weight: 650;
		font-size: 0.875rem;
	}
</style>
