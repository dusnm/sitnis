<script lang="ts">
	// Above every page: "Osveži" when a new version is out, and once after
	// an update, what's new in it.
	import { updated } from '$app/state';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import Sparkles from '@lucide/svelte/icons/sparkles';
	import X from '@lucide/svelte/icons/x';
	import { release } from '#lib/changelog.ts';
	import { reload, update } from '#lib/update.svelte.ts';

	const notes = $derived(update.whatsNew ? release(update.whatsNew) : undefined);
</script>

{#if updated.current && !update.dismissed}
	<div class="notice update" role="status">
		<RefreshCw size={20} aria-hidden="true" />
		<span class="text">Dostupna je nova verzija Sitniša.</span>
		<button class="btn small primary" onclick={reload}>Osveži</button>
		<button class="close" aria-label="Kasnije" title="Kasnije" onclick={() => (update.dismissed = true)}><X size={18} /></button>
	</div>
{:else if update.whatsNew}
	<div class="notice update" role="status">
		<Sparkles size={20} aria-hidden="true" />
		<div class="text stack">
			<strong>Sitniš je ažuriran na verziju {update.whatsNew}</strong>
			{#if notes}
				<ul>
					{#each notes.highlights.slice(0, 3) as h (h)}<li>{h}</li>{/each}
				</ul>
				{#if notes.action}<p><strong>{notes.action}</strong></p>{/if}
			{/if}
			<a href="/whats-new" onclick={() => (update.whatsNew = null)}>Šta je novo</a>
		</div>
		<button class="close" aria-label="Zatvori" title="Zatvori" onclick={() => (update.whatsNew = null)}><X size={18} /></button>
	</div>
{/if}

<style>
	.update {
		display: flex;
		align-items: flex-start;
		gap: 10px;
	}

	.update > :global(svg) {
		flex: none;
		margin-top: 2px;
	}

	.text {
		flex: 1;
		min-width: 0;
		align-self: center;
	}

	.stack {
		gap: 6px;
	}

	ul,
	p {
		margin: 0;
	}

	ul {
		padding-left: 1.2em;
	}

	.btn {
		align-self: center;
	}

	.close {
		flex: none;
		display: grid;
		place-items: center;
		width: 32px;
		height: 32px;
		margin: -4px -6px -4px 0;
		border: 0;
		border-radius: 8px;
		background: none;
		color: inherit;
		cursor: pointer;
	}

	.close:hover {
		background: color-mix(in srgb, currentColor 10%, transparent);
	}
</style>
