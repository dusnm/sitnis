<script lang="ts">
	// Podešavanja → Izgled on a phone: which four pages its bottom bar
	// holds, two on each side of Skeniraj. A preview of the bar, and every
	// page as a chip: tapping a chosen one takes it out (its place stays
	// empty), tapping another fills the first empty place. Saved once all
	// four are chosen; the rest are in the top bar's "more" menu.
	import ScanQrCode from '@lucide/svelte/icons/scan-qr-code';
	import { DEFAULT_PHONE_TABS, PHONE_TABS, type PhoneTab } from '#lib/prefs.ts';
	import { PHONE_PLACES } from '#lib/phoneTabs.ts';
	import { settings, update } from '#lib/settings.svelte.ts';
	import { untrack } from 'svelte';

	let draft = $state<(PhoneTab | null)[]>([...settings.phone_tabs]);

	// Settings loaded from the server (or changed elsewhere) replace a
	// finished bar; one being changed stays.
	$effect(() => {
		const saved = [...settings.phone_tabs];
		untrack(() => {
			if (draft.every(Boolean) && draft.join() !== saved.join()) draft = saved;
		});
	});

	const missing = $derived(draft.filter((t) => !t).length);
	const isDefault = $derived(draft.join() === DEFAULT_PHONE_TABS.join());
	const left = ['', 'još jednu stranicu', 'još dve stranice', 'još tri stranice', 'četiri stranice'];

	function save() {
		if (draft.every(Boolean)) update({ phone_tabs: draft as PhoneTab[] });
	}

	function toggle(t: PhoneTab) {
		const i = draft.indexOf(t);
		if (i >= 0) {
			draft[i] = null;
			return;
		}

		const free = draft.indexOf(null);
		if (free < 0) return;
		draft[free] = t;
		save();
	}

	function reset() {
		draft = [...DEFAULT_PHONE_TABS];
		save();
	}

	// The bar's five places, Skeniraj in the middle.
	const slots = [0, 1, -1, 2, 3];
</script>

<h3 id="bar-label">Donja traka</h3>
<p class="small muted lead">Četiri stranice na dnu ekrana, po dve sa svake strane dugmeta Skeniraj. Ostale su u meniju ⋮ gore desno.</p>

<div class="preview" aria-hidden="true">
	{#each slots as i (i)}
		{#if i < 0}
			<span class="cell scan"><span class="icon"><ScanQrCode size={22} strokeWidth={2} /></span>Skeniraj</span>
		{:else if draft[i]}
			{@const p = PHONE_PLACES[draft[i]]}
			<span class="cell"><span class="icon"><p.icon size={20} /></span>{p.label}</span>
		{:else}
			<span class="cell empty"><span class="icon"></span>&nbsp;</span>
		{/if}
	{/each}
</div>

<div class="chips" role="group" aria-labelledby="bar-label">
	{#each PHONE_TABS as t (t)}
		{@const p = PHONE_PLACES[t]}
		{@const on = draft.includes(t)}
		<button type="button" class="chip" aria-pressed={on} disabled={!on && missing === 0} onclick={() => toggle(t)}>
			<p.icon size={16} aria-hidden="true" />
			{p.label}
		</button>
	{/each}
</div>

<div class="foot">
	<p class="small" class:muted={!missing} class:todo={missing} role="status">
		{missing ? `Izaberite ${left[missing]}.` : 'Dodirnite izabranu stranicu da biste je izbacili iz trake.'}
	</p>
	<button type="button" class="btn ghost small" disabled={isDefault} onclick={reset}>Podrazumevana</button>
</div>

<style>
	.lead {
		margin: 0 0 16px;
		line-height: 1.5;
	}

	/* The bar as the phone shows it, smaller. */
	.preview {
		display: grid;
		grid-template-columns: repeat(5, minmax(0, 1fr));
		align-items: end;
		padding: 26px 4px 8px;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--surface);
	}

	.cell {
		display: grid;
		justify-items: center;
		gap: 2px;
		min-width: 0;
		color: var(--muted);
		font-size: min(0.68rem, 2.6vw);
		font-weight: 550;
		white-space: nowrap;
	}

	.cell .icon {
		display: grid;
		place-items: center;
		width: 44px;
		height: 28px;
		border-radius: 14px;
	}

	.cell.empty .icon {
		border: 1.5px dashed var(--muted);
	}

	.cell.scan {
		color: var(--accent);
		font-weight: 650;
	}

	.cell.scan .icon {
		width: 46px;
		height: 46px;
		margin-top: -22px;
		border-radius: 50%;
		background: var(--accent);
		color: var(--on-accent);
	}

	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 10px;
		margin-top: 20px;
	}

	.chip {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		min-height: 40px;
		padding: 0 14px;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-size: 0.9rem;
		cursor: pointer;
	}

	.chip[aria-pressed='true'] {
		border-color: var(--accent);
		background: var(--accent-soft);
		color: var(--accent);
	}

	.chip:disabled {
		opacity: 0.5;
		cursor: default;
	}

	.foot {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 16px;
		margin-top: 18px;
	}

	.foot p {
		margin: 0;
		line-height: 1.5;
	}

	.todo {
		color: var(--accent);
		font-weight: 600;
	}
</style>
