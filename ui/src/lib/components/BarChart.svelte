<script lang="ts">
	// Bars in the accent color, drawn as SVG; a table with the same numbers
	// is there for screen readers.
	interface Bar {
		/** Short axis label, shown when there's room. */
		label: string;
		/** Long description: the hover card's heading and the table row. */
		title: string;
		value: number;
		/** Formatted value. */
		text: string;
	}

	// line: the same values as a line over a shaded area, a point per bar.
	let { bars, caption, line = false }: { bars: Bar[]; caption: string; line?: boolean } = $props();

	const W = 600;
	const H = 180;
	const AXIS = 22;
	const max = $derived(Math.max(1, ...bars.map((b) => b.value)));
	const step = $derived(W / Math.max(1, bars.length));
	const gap = $derived(Math.min(6, step * 0.25));
	// Labels every k bars so they don't overlap (about 40 px each).
	const every = $derived(Math.max(1, Math.ceil(40 / step)));

	// Each bar's top, which is where the line passes.
	const top = (v: number) => H - AXIS - (Math.max(0, v) / max) * (H - AXIS - 8);
	const points = $derived(bars.map((b, i) => `${(i + 0.5) * step},${top(b.value)}`).join(' '));
	const area = $derived(`M${step / 2},${H - AXIS} L${points.replaceAll(' ', ' L')} L${W - step / 2},${H - AXIS} Z`);

	// The bar under the pointer, or the one last tapped: a tap shows its
	// card, the same bar again or a tap anywhere else hides it. Where the
	// card goes:
	// above the bar's top, centred on it, kept inside the chart's width.
	let svg = $state<SVGSVGElement>();
	let figW = $state(0);
	let tipW = $state(0);
	let hovered = $state<number | null>(null);
	let barTop = $state(0);
	const tipLeft = $derived.by(() => {
		if (hovered === null) return 0;
		const centre = ((hovered + 0.5) / bars.length) * figW;
		return Math.min(Math.max(centre - tipW / 2, 0), Math.max(0, figW - tipW));
	});

	let figure = $state<HTMLElement>();

	function tap(e: PointerEvent, i: number) {
		if (e.pointerType !== 'mouse') {
			if (hovered === i) hovered = null;
			else show(i);
		}
	}

	function outside(e: PointerEvent) {
		if (hovered !== null && figure && !figure.contains(e.target as Node)) hovered = null;
	}

	function show(i: number) {
		hovered = i;
		const h = svg?.getBoundingClientRect().height ?? H;
		barTop = (top(bars[i].value) / H) * h;
	}
</script>

<svelte:document onpointerdown={outside} />

<figure class="chart" bind:this={figure} bind:clientWidth={figW}>
	<svg bind:this={svg} onpointerleave={(e) => e.pointerType === 'mouse' && (hovered = null)} viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={caption}>
		<line x1="0" y1={H - AXIS} x2={W} y2={H - AXIS} class="axis" />
		{#each bars as b, i (i)}
			{@const h = H - AXIS - top(b.value)}
			<!-- The card is for the eye; the table below gives screen readers
			     the same date and amount for every bar. -->
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<g class:on={hovered === i} onpointerenter={(e) => e.pointerType === 'mouse' && show(i)} onpointerdown={(e) => tap(e, i)}>
				<rect x={i * step} y="0" width={step} height={H - AXIS} class="hit" />
				{#if !line}<rect x={i * step + gap / 2} y={H - AXIS - h} width={Math.max(1, step - gap)} height={h} rx="3" class="bar" />{/if}
			</g>
		{/each}
		{#if line && bars.length}
			<path d={area} class="area" />
			<polyline {points} class="line" />
		{/if}
	</svg>
	<!-- The hovered point: drawn here, as the stretched SVG would make a
	     circle an oval. -->
	{#if line && hovered !== null && bars[hovered]}
		<span class="dot" aria-hidden="true" style:left="{((hovered + 0.5) / bars.length) * figW}px" style:top="{barTop}px"></span>
	{/if}
	{#if hovered !== null && bars[hovered]}
		<div class="tip" aria-hidden="true" bind:clientWidth={tipW} style:left="{tipLeft}px" style:top="{barTop}px">
			<span class="when">{bars[hovered].title}</span>
			<span class="num">{bars[hovered].text}</span>
		</div>
	{/if}
	<div class="labels" aria-hidden="true">
		{#each bars as b, i (i)}
			<span style:width="{100 / bars.length}%">{i % every === 0 ? b.label : ''}</span>
		{/each}
	</div>
	<!-- Hidden by a wrapper: a table ignores .sr-only's 1px height and would
	     stretch the page by its full length below the content. -->
	<div class="sr-only">
		<table>
			<caption>{caption}</caption>
			<tbody>
				{#each bars as b, i (i)}
					<tr><th scope="row">{b.title}</th><td>{b.text}</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
</figure>

<style>
	.chart {
		position: relative;
		margin: 0;
	}

	svg {
		display: block;
		width: 100%;
		height: 180px;
	}

	.axis {
		stroke: var(--border);
		stroke-width: 1;
		vector-effect: non-scaling-stroke;
	}

	.hit {
		fill: transparent;
	}

	.bar {
		fill: var(--accent);
	}

	.line {
		fill: none;
		stroke: var(--accent);
		stroke-width: 2;
		stroke-linejoin: round;
		vector-effect: non-scaling-stroke;
		pointer-events: none;
	}

	.area {
		fill: color-mix(in srgb, var(--accent) 14%, transparent);
		pointer-events: none;
	}

	.dot {
		position: absolute;
		width: 10px;
		height: 10px;
		margin: -5px 0 0 -5px;
		border: 2px solid var(--surface);
		border-radius: 50%;
		background: var(--accent-strong);
		pointer-events: none;
	}

	g.on .bar {
		fill: var(--accent-strong);
	}

	/* The hovered bar's date and amount, just above it. */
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
		transform: translateY(calc(-100% - 6px));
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

	.labels {
		display: flex;
		margin-top: -18px;
		color: var(--muted);
		font-size: 0.7rem;
	}

	.labels span {
		overflow: visible;
		text-align: center;
		white-space: nowrap;
	}
</style>
