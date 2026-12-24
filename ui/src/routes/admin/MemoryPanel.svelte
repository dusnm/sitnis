<script lang="ts">
	// The server's memory, read every 5 seconds while the page is open
	// and showing: the figures now and a chart of the last 5 minutes. The
	// readings live here only; they start over when the page is opened.
	import MemoryStick from '@lucide/svelte/icons/memory-stick';
	import { onDestroy, onMount } from 'svelte';
	import { addSample, bytes, chartPath, chartTop, loadMemory, used, type Memory } from '#lib/admin.ts';

	const EVERY = 5000;
	const SLOTS = 60; // 5 minutes of readings
	const FIRST = 12; // the chart's width at first: a minute, widening to 5
	const W = 600;
	const H = 120;

	let readings = $state<Memory[]>([]);
	let failed = $state(false);
	let timer: ReturnType<typeof setTimeout> | undefined;
	let stopped = false;

	async function tick() {
		clearTimeout(timer);
		if (stopped) return;
		try {
			readings = addSample(readings, await loadMemory(), SLOTS);
			failed = false;
		} catch {
			failed = true;
		}

		if (!stopped && document.visibilityState === 'visible') timer = setTimeout(tick, EVERY);
	}

	// A hidden tab stops reading; showing it again reads at once.
	function visibility() {
		if (document.visibilityState === 'visible') tick();
		else clearTimeout(timer);
	}

	onMount(() => {
		tick();
		document.addEventListener('visibilitychange', visibility);
	});

	onDestroy(() => {
		stopped = true;
		clearTimeout(timer);
		if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', visibility);
	});

	const now = $derived(readings.at(-1));
	const series = $derived(readings.map(used));
	const heaps = $derived(readings.map((m) => m.heap_bytes));
	const top = $derived(chartTop(series));
	// Until there are 5 minutes of readings, the chart spans what there is
	// (at least a minute), so the first readings aren't a sliver.
	const slots = $derived(Math.min(SLOTS, Math.max(FIRST, readings.length)));
	const span = $derived(Math.round(((slots - 1) * EVERY) / 60000) || 1);
	const lastly = $derived(span === 1 ? 'poslednji minut' : `poslednjih ${span} minuta`);
	const main = $derived(chartPath(series, W, H, top, slots));
	const heap = $derived(chartPath(heaps, W, H, top, slots));
	const peak = $derived(series.length ? Math.max(...series) : 0);
	const share = $derived(now?.limit_bytes ? Math.round((used(now) / now.limit_bytes) * 100) : 0);
</script>

<section class="memory" aria-labelledby="memory-title">
	<div class="figures">
		<div class="title">
			<span class="chip sm" aria-hidden="true"><MemoryStick size={16} /></span>
			<h3 id="memory-title">Memorija</h3>
			{#if failed}
				<span class="status warn">nema odgovora</span>
			{:else if now}
				<span class="status good live">uživo</span>
			{/if}
		</div>

		{#if now}
			<div class="big num" aria-live="off">{bytes(used(now))}</div>
			<div class="small muted">
				{#if now.limit_bytes}
					od {bytes(now.limit_bytes)} dozvoljenih · {share}%
				{:else}
					{now.rss_bytes ? 'u radnoj memoriji' : 'koliko Go drži od sistema'} · bez ograničenja
				{/if}
			</div>
			{#if now.limit_bytes}
				<div class="meter limit" class:high={share >= 85} aria-hidden="true"><span style:width="{Math.min(100, share)}%"></span></div>
			{/if}

			<dl class="facts">
				<div><dt>Heap</dt><dd class="num">{bytes(now.heap_bytes)}</dd></div>
				<div><dt>Go od sistema</dt><dd class="num">{bytes(now.runtime_bytes)}</dd></div>
				<div><dt>Gorutine</dt><dd class="num">{now.goroutines}</dd></div>
				<div><dt>Čišćenja (GC)</dt><dd class="num">{now.gc_runs.toLocaleString('sr-Latn-RS')}</dd></div>
			</dl>
		{:else if !failed}
			<div class="big num muted">…</div>
		{/if}
	</div>

	<figure class="chart">
		<div class="plot">
		<svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" role="img" aria-label="Memorija, {lastly}{now ? `, sada ${bytes(used(now))}` : ''}">
			<defs>
				<linearGradient id="memory-fill" x1="0" y1="0" x2="0" y2="1">
					<stop offset="0%" stop-color="var(--accent)" stop-opacity="0.32" />
					<stop offset="100%" stop-color="var(--accent)" stop-opacity="0.02" />
				</linearGradient>
			</defs>
			{#each [0.25, 0.5, 0.75] as g (g)}
				<line class="grid" x1="0" x2={W} y1={H * g} y2={H * g} />
			{/each}
			{#if main.line}
				<path class="area" d={main.area} fill="url(#memory-fill)" />
				<path class="heap" d={heap.line} />
				<path class="line" d={main.line} />
			{/if}
		</svg>
		{#if series.length}
			<span class="axis top num">{bytes(top)}</span>
			<span class="axis zero num">0</span>
		{/if}
		</div>
		<figcaption class="small muted">
			<span class="key"><span class="swatch main"></span>{now?.rss_bytes === 0 ? 'Go od sistema' : 'radna memorija'}</span>
			<span class="key"><span class="swatch heap"></span>heap</span>
			<span class="when">{series.length > 1 ? `najviše ${bytes(peak)} · ` : ''}{lastly}, na 5 s</span>
		</figcaption>
	</figure>
</section>

<style>
	.memory {
		display: grid;
		grid-template-columns: minmax(220px, 1fr) 2fr;
		gap: 28px;
		padding-top: 22px;
		border-top: 1px dashed var(--border);
	}

	@container (max-width: 640px) {
		.memory {
			grid-template-columns: 1fr;
			gap: 20px;
		}
	}

	.figures {
		display: flex;
		flex-direction: column;
		gap: 6px;
		min-width: 0;
	}

	.title {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 10px;
	}

	h3 {
		margin: 0;
		font-size: 1rem;
	}

	.big {
		font-size: 1.75rem;
		font-weight: 700;
		letter-spacing: -0.03em;
		line-height: 1.15;
	}

	.limit {
		margin-top: 6px;
	}

	.limit.high > span {
		background: var(--danger);
	}

	.facts {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 14px 20px;
		margin: 18px 0 0;
	}

	.facts dt {
		color: var(--muted);
		font-size: 0.75rem;
	}

	.facts dd {
		margin: 3px 0 0;
		font-size: 0.9375rem;
		font-weight: 600;
	}

	.chart {
		display: flex;
		flex-direction: column;
		gap: 12px;
		min-width: 0;
		margin: 0;
	}

	.plot {
		position: relative;
	}

	/* The scale, outside the SVG so its text isn't stretched. */
	.axis {
		position: absolute;
		left: 10px;
		color: var(--muted);
		font-size: 0.6875rem;
		pointer-events: none;
	}

	.axis.top {
		top: 6px;
	}

	.axis.zero {
		bottom: 6px;
	}

	svg {
		display: block;
		width: 100%;
		height: 160px;
		padding: 22px 0 10px;
		border-radius: var(--radius-sm);
		background: color-mix(in srgb, var(--surface-2) 45%, transparent);
		overflow: visible;
	}

	.grid {
		stroke: var(--border);
		stroke-dasharray: 3 5;
		vector-effect: non-scaling-stroke;
	}

	.line {
		fill: none;
		stroke: var(--accent);
		stroke-width: 2.25;
		stroke-linejoin: round;
		stroke-linecap: round;
		vector-effect: non-scaling-stroke;
	}

	.heap {
		fill: none;
		stroke: var(--muted);
		stroke-width: 1.5;
		stroke-dasharray: 4 4;
		vector-effect: non-scaling-stroke;
	}

	figcaption {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px 18px;
	}

	.key {
		display: inline-flex;
		align-items: center;
		gap: 7px;
	}

	.swatch {
		width: 16px;
		height: 0;
		border-top: 2.5px solid var(--accent);
	}

	.swatch.heap {
		border-top: 2px dashed var(--muted);
	}

	.when {
		margin-left: auto;
	}
</style>
