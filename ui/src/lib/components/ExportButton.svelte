<script lang="ts">
	// Preuzmi: every item matching the filters as a spreadsheet, downloaded
	// or on phones handed to the share sheet. One button in two parts, the
	// format menu under the second; greyed out until a filter narrows the
	// items. On phones it fills the width it's given. The same on Računi and
	// Stavke: it always exports the items.
	import { get } from '#lib/api.ts';
	import { categories } from '#lib/categories.svelte.ts';
	import { canShareFiles, saveFile, shareFile } from '#lib/files.ts';
	import { activeCount, filterQuery, type Filters } from '#lib/filters.ts';
	import { message } from '#lib/messages.ts';
	import { reportCurrency } from '#lib/view.svelte.ts';

	let { applied, onerror }: { applied: Filters; onerror: (message: string) => void } = $props();

	const FORMATS = {
		xlsx: { label: 'Excel (.xlsx)', type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' },
		ods: { label: 'LibreOffice (.ods)', type: 'application/vnd.oasis.opendocument.spreadsheet' }
	} as const;
	type Format = keyof typeof FORMATS;
	const FORMAT_KEY = 'sitnis.exportFormat';

	let exporting = $state<Format | null>(null);
	// The format the button downloads: Excel unless another was picked.
	let format = $state<Format>(
		typeof localStorage !== 'undefined' && localStorage.getItem(FORMAT_KEY) === 'ods' ? 'ods' : 'xlsx'
	);
	let open = $state(false);
	let menu = $state<HTMLElement>();

	const active = $derived(activeCount(applied) > 0);

	function pick(f: Format) {
		format = f;
		open = false;
		try {
			localStorage.setItem(FORMAT_KEY, f);
		} catch {
			// Private mode: the choice lasts for the visit.
		}
		download(f);
	}

	// The format menu closes on a click outside it and on Escape.
	function outside(e: PointerEvent) {
		if (open && menu && !menu.contains(e.target as Node)) open = false;
	}

	function escape(e: KeyboardEvent) {
		if (open && e.key === 'Escape') open = false;
	}

	async function download(f: Format) {
		exporting = f;
		try {
			const query = { ...filterQuery(applied, categories.list), format: f, convert_to: reportCurrency() };
			const { data } = await get<Blob>('/items/export', { query, blob: true });
			const day = new Date().toLocaleDateString('en-CA', { timeZone: 'Europe/Belgrade' });
			const file = new File([data], `sitnis-stavke-${day}.${f}`, { type: FORMATS[f].type });
			if (canShareFiles(file.type)) await shareFile(file, 'Sitniš: stavke');
			else saveFile(file);
		} catch (err) {
			console.error('Preuzimanje stavki nije uspelo', err);
			onerror(message(err));
		} finally {
			exporting = null;
		}
	}
</script>

<svelte:window onpointerdown={outside} onkeydown={escape} />

<div class="export" bind:this={menu}>
	<div class="split" role="group" aria-label="Preuzmi stavke">
		<button
			class="btn small"
			disabled={!active || !!exporting}
			title={active
				? `Sve stavke za ove filtere, kao ${FORMATS[format].label}`
				: 'Izaberite filtere da biste preuzeli stavke'}
			aria-label={`Preuzmi stavke .${format}`}
			onclick={() => download(format)}
		>
			{#if exporting}<span class="spinner"></span>{:else}<svg class="icon" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M8 2v8m-3.5-3.5L8 10l3.5-3.5M3 13h10" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>{/if}
			<span class="label">Preuzmi <span class="ext">.{format}</span></span>
		</button>
		<button
			class="btn small more"
			disabled={!active || !!exporting}
			aria-haspopup="menu"
			aria-expanded={open}
			aria-label="Izaberi format"
			onclick={() => (open = !open)}
		>
			<svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true"><path d="M2.5 4.5 6 8l3.5-3.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
		</button>
	</div>
	{#if open}
		<div class="menu card" role="menu">
			<div class="small muted hint">Stavke za ove filtere</div>
			{#each Object.entries(FORMATS) as [f, info] (f)}
				<button class="btn ghost small" role="menuitemradio" aria-checked={f === format} onclick={() => pick(f as Format)}>
					<span class="check" aria-hidden="true">{f === format ? '✓' : ''}</span>
					{info.label}
				</button>
			{/each}
		</div>
	{/if}
</div>

<style>
	.export {
		position: relative;
	}

	.split {
		display: flex;
	}

	.split .btn:first-child {
		border-top-right-radius: 0;
		border-bottom-right-radius: 0;
		white-space: nowrap;
	}

	.split .more {
		border-top-left-radius: 0;
		border-bottom-left-radius: 0;
		border-left-width: 0;
		padding: 0 8px;
	}

	.split .btn:disabled {
		opacity: 0.45;
	}

	.split .icon {
		flex: none;
	}

	.ext {
		font-weight: 400;
		opacity: 0.75;
	}

	.menu {
		position: absolute;
		right: 0;
		top: calc(100% + 6px);
		z-index: 20;
		min-width: 200px;
		padding: 6px;
		display: grid;
		gap: 2px;
	}

	.hint {
		padding: 4px 8px 6px;
	}

	.menu .btn {
		justify-content: flex-start;
		width: 100%;
		padding: 0 12px 0 8px;
	}

	.menu .btn:hover,
	.menu .btn:focus-visible {
		background: var(--surface-2);
		outline: none;
	}

	.check {
		display: inline-block;
		width: 1.2em;
	}

	@media (max-width: 720px) {
		.split .btn:first-child {
			flex: 1;
			justify-content: center;
		}
	}
</style>
