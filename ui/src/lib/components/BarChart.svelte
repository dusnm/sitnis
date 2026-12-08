<script lang="ts">
	// Bars in the accent color, drawn as SVG; a table with the same numbers
	// is there for screen readers.
	interface Bar {
		/** Short axis label, shown when there's room. */
		label: string;
		/** Long description: tooltip and table row. */
		title: string;
		value: number;
		/** Formatted value. */
		text: string;
	}

	let { bars, caption }: { bars: Bar[]; caption: string } = $props();

	const W = 600;
	const H = 180;
	const AXIS = 22;
	const max = $derived(Math.max(1, ...bars.map((b) => b.value)));
	const step = $derived(W / Math.max(1, bars.length));
	const gap = $derived(Math.min(6, step * 0.25));
	// Labels every k bars so they don't overlap (about 40 px each).
	const every = $derived(Math.max(1, Math.ceil(40 / step)));
</script>

<figure class="chart">
	<svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={caption}>
		<line x1="0" y1={H - AXIS} x2={W} y2={H - AXIS} class="axis" />
		{#each bars as b, i (i)}
			{@const h = (Math.max(0, b.value) / max) * (H - AXIS - 8)}
			<g>
				<title>{b.title}: {b.text}</title>
				<rect x={i * step} y="0" width={step} height={H - AXIS} class="hit" />
				<rect x={i * step + gap / 2} y={H - AXIS - h} width={Math.max(1, step - gap)} height={h} rx="3" class="bar" />
			</g>
		{/each}
	</svg>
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

	g:hover .bar {
		fill: var(--accent-strong);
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
