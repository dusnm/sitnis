<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import FileX from '@lucide/svelte/icons/file-x';
	import ScrollText from '@lucide/svelte/icons/scroll-text';
	import Search from '@lucide/svelte/icons/search';
	import { loadLogs, type LogQuery, type LogRecord } from '#lib/admin.ts';
	import Toggle from '#lib/components/Toggle.svelte';
	import { message } from '#lib/messages.ts';

	let level = $state<LogQuery['level']>('WARN');
	let q = $state('');
	let requests = $state(false);

	let records = $state<LogRecord[]>([]);
	let enabled = $state(true);
	let before = $state<string | undefined>(undefined);
	let more = $state(false);
	let loading = $state(false);
	let error = $state('');
	let seq = 0;

	const time = new Intl.DateTimeFormat('sr-Latn-RS', {
		day: 'numeric',
		month: 'numeric',
		hour: '2-digit',
		minute: '2-digit',
		second: '2-digit'
	});

	async function load(older = false) {
		const mine = ++seq;
		loading = true;
		error = '';
		try {
			const page = await loadLogs({ level, q, requests, before: older ? before : undefined });
			if (mine !== seq) return;
			enabled = page.enabled;
			records = older ? [...records, ...page.records] : page.records;
			before = page.before;
			more = page.more;
		} catch (err) {
			error = message(err);
		} finally {
			if (mine === seq) loading = false;
		}
	}

	let timer: ReturnType<typeof setTimeout> | undefined;
	$effect(() => {
		void level;
		void requests;
		void q;
		clearTimeout(timer);
		timer = setTimeout(() => load(), 250);
	});

	const levelClass = (l: string) => (l === 'ERROR' ? 'bad' : l === 'WARN' ? 'warn' : l === 'DEBUG' ? 'debug' : 'info');
	// slog writes durations in nanoseconds.
	const show = (k: string, v: unknown) =>
		k === 'duration' && typeof v === 'number'
			? `${(v / 1e6).toLocaleString('sr-Latn-RS', { maximumFractionDigits: 1 })} ms`
			: typeof v === 'string'
				? v
				: JSON.stringify(v);

	const LEVELS: { id: LogQuery['level']; label: string }[] = [
		{ id: 'ERROR', label: 'Greške' },
		{ id: 'WARN', label: 'Upozorenja' },
		{ id: 'INFO', label: 'Obaveštenja' },
		{ id: 'DEBUG', label: 'Sve' }
	];

	/** A request record's method, path and status; null for others. */
	const request = (r: LogRecord) =>
		r.message === 'http request'
			? { method: String(r.attrs.method ?? ''), path: String(r.attrs.path ?? ''), status: Number(r.attrs.status ?? 0) }
			: null;

	const statusClass = (n: number) => (n >= 500 ? 'bad' : n >= 400 ? 'warn' : 'good');
</script>

<svelte:head><title>Dnevnik · Administracija · Sitniš</title></svelte:head>

<p class="muted intro">
	Dnevnik servera, najnovije prvo. Čuva se pet datoteka do 10 MB, ne duže od 14 dana; polja koja liče na tajne su
	skrivena.
</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

<section class="card stack" aria-labelledby="log-title">
	<div class="cardhead">
		<h2 id="log-title"><ScrollText size={20} aria-hidden="true" /> Dnevnik</h2>
		{#if enabled && records.length}<span class="count">{records.length}{more ? '+' : ''}</span>{/if}
	</div>

	<div class="filters">
		<div class="switch" role="group" aria-label="Najmanji nivo">
			{#each LEVELS as l (l.id)}
				<button class:on={level === l.id} aria-pressed={level === l.id} onclick={() => (level = l.id)}>{l.label}</button>
			{/each}
		</div>
		<label class="search">
			<Search size={18} aria-hidden="true" />
			<input type="search" bind:value={q} placeholder="Traži, npr. smtp ili ime posla" aria-label="Zapisi koji sadrže" />
		</label>
		<span class="requests">
			<Toggle checked={requests} labelledby="requests-label" onchange={(v) => (requests = v)} />
			<span id="requests-label" class="small">Zahtevi</span>
		</span>
	</div>

	{#if !enabled}
		<div class="off">
			<span class="chip sm idle" aria-hidden="true"><FileX size={16} /></span>
			<span>
				Server ne čuva dnevnik u datotekama. Postavite <code>APP_LOG_DIR</code> (u Dockeru podrazumevano
				<code>/var/log/sitnis</code>, na posebnom volumenu) i ponovo pokrenite server.
			</span>
		</div>
	{:else if !records.length && !loading}
		<p class="empty-row"><ScrollText size={18} aria-hidden="true" /> Nema zapisa za ovaj izbor.</p>
	{:else}
		<ol class="log">
			{#each records as r, i (r.time + i)}
				{@const req = request(r)}
				<li class={levelClass(r.level)}>
					<details>
						<summary>
							<ChevronRight size={14} aria-hidden="true" class="caret" />
							<time class="when" datetime={r.time}>{time.format(new Date(r.time))}</time>
							<span class="level">{r.level}</span>
							{#if req}
								<span class="line">
									<span class="method">{req.method}</span>
									<span class="path">{req.path}</span>
									<span class="code {statusClass(req.status)}">{req.status}</span>
								</span>
							{:else}
								<span class="line msg">{r.message}</span>
							{/if}
							{#if typeof r.attrs.error === 'string'}<span class="err">{r.attrs.error}</span>{/if}
						</summary>
						<dl class="attrs">
							{#each Object.entries(r.attrs).sort(([a], [b]) => a.localeCompare(b)) as [k, v] (k)}
								<dt>{k}</dt>
								<dd>{show(k, v)}</dd>
							{/each}
						</dl>
					</details>
				</li>
			{/each}
		</ol>
	{/if}

	{#if loading}<p class="muted"><span class="spinner"></span> Učitavanje…</p>{/if}
	{#if more && !loading}
		<div class="older"><button class="btn small" onclick={() => load(true)}>Učitaj starije</button></div>
	{/if}
</section>

<style>
	.filters {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 14px 18px;
	}

	.search {
		position: relative;
		flex: 1;
		min-width: 200px;
	}

	.search > :global(.lucide-icon) {
		position: absolute;
		top: 50%;
		left: 12px;
		translate: 0 -50%;
		color: var(--muted);
		pointer-events: none;
	}

	.search input {
		width: 100%;
		padding-left: 40px;
		min-height: 44px;
	}

	.requests {
		display: inline-flex;
		align-items: center;
		gap: 8px;
	}

	.off {
		display: flex;
		align-items: center;
		gap: 14px;
		padding: 14px 16px;
		border: 1px dashed var(--border);
		border-radius: var(--radius-sm);
		color: var(--muted);
		font-size: 0.875rem;
	}

	/* The log as a console: a colored edge for the level, monospace. */
	.log {
		--edge: var(--border);
		/* No margin-top here: the card's .stack spaces it from the filters. */
		margin-bottom: 0;
		margin-inline: 0;
		padding: 0;
		list-style: none;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: color-mix(in srgb, var(--surface-2) 40%, var(--surface));
		font-family: var(--font-amount);
		font-size: 0.8125rem;
		overflow: hidden;
	}

	.log > li {
		border-left: 3px solid var(--edge);
	}

	.log > li + li {
		border-top: 1px solid var(--border);
	}

	.log > li.bad {
		--edge: var(--danger);
		--lvl: var(--danger);
	}

	.log > li.warn {
		--edge: var(--warn);
		--lvl: var(--warn);
	}

	.log > li.info {
		--edge: var(--accent);
		--lvl: var(--accent-strong);
	}

	.log > li.debug {
		--lvl: var(--muted);
	}

	summary {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 4px 12px;
		padding: 11px 16px 11px 12px;
		cursor: pointer;
		list-style: none;
	}

	summary::-webkit-details-marker {
		display: none;
	}

	summary:hover {
		background: color-mix(in srgb, var(--surface-2) 60%, transparent);
	}

	summary :global(.caret) {
		align-self: center;
		color: var(--muted);
		transition: rotate 0.15s;
	}

	details[open] summary :global(.caret) {
		rotate: 90deg;
	}

	.when {
		color: var(--muted);
		white-space: nowrap;
	}

	.level {
		min-width: 5ch;
		color: var(--lvl, var(--muted));
		font-weight: 700;
	}

	.line {
		flex: 1;
		min-width: 0;
		font-family: var(--font);
		font-size: 0.875rem;
		overflow-wrap: anywhere;
	}

	.method {
		margin-right: 6px;
		padding: 0 6px;
		border-radius: 4px;
		background: var(--surface-2);
		font-family: var(--font-amount);
		font-size: 0.75rem;
		font-weight: 650;
	}

	.path {
		font-family: var(--font-amount);
		font-size: 0.8125rem;
	}

	.code {
		margin-left: 6px;
		font-family: var(--font-amount);
		font-size: 0.8125rem;
		font-weight: 700;
	}

	.code.good {
		color: var(--good);
	}

	.code.warn {
		color: var(--warn);
	}

	.code.bad {
		color: var(--danger);
	}

	.err {
		flex-basis: 100%;
		padding-left: 26px;
		color: var(--danger);
		overflow-wrap: anywhere;
	}

	.attrs {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: 6px 20px;
		margin: 0;
		padding: 14px 18px 16px 38px;
		border-top: 1px dashed var(--border);
		background: var(--surface);
		font-size: 0.75rem;
	}

	.attrs dt {
		color: var(--muted);
	}

	.attrs dd {
		margin: 0;
		overflow-wrap: anywhere;
	}

	.older {
		display: flex;
		padding-top: 4px;
		justify-content: center;
	}
</style>
