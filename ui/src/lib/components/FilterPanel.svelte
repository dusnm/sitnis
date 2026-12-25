<script lang="ts">
	// The filters of Računi and Stavke (see filters.ts). The form edits a
	// copy of the applied filters; Primeni applies it. On phones it shows
	// only when open (the header's Filteri button).
	import { categories } from '#lib/categories.svelte.ts';
	import DateField from '#lib/components/DateField.svelte';
	import { activeCount, GROUP, noFilters, UNCATEGORIZED, type Filters } from '#lib/filters.ts';
	import { session } from '#lib/session.svelte.ts';

	let {
		view,
		applied,
		open = false,
		onapply
	}: {
		view: 'expenses' | 'items';
		applied: Filters;
		open?: boolean;
		onapply: (f: Filters) => void;
	} = $props();

	// The form's copy, reset whenever the applied filters change.
	let form = $state<Filters>(noFilters());
	$effect(() => {
		form = { ...applied };
	});

	function apply(e: SubmitEvent) {
		e.preventDefault();
		onapply(form);
	}

	const receipts = $derived(view === 'expenses');
	const shared = $derived((session.household?.members.length ?? 0) > 1);
</script>

<form class="card glow filters" class:open onsubmit={apply}>
	<label class="field wide">
		<span>{receipts ? 'Sadrži stavku' : 'Naziv'}</span>
		<input type="search" bind:value={form.q} placeholder="npr. mleko" />
	</label>
	<label class="field">
		<span>Prodavac</span>
		<input type="search" bind:value={form.merchant} placeholder="npr. Lidl" />
	</label>
	<label class="field">
		<span>{receipts ? 'Stavka iz kategorije' : 'Kategorija'}</span>
		<select bind:value={form.category}>
			<option value="">Sve</option>
			<option value={UNCATEGORIZED}>Bez kategorije</option>
			{#if categories.groups.length}
				<optgroup label="Grupe">
					{#each categories.groups as g (g.id)}
						<option value={GROUP + g.id}>{g.name}</option>
					{/each}
				</optgroup>
				<optgroup label="Kategorije">
					{#each categories.list as c (c.id)}
						<option value={c.id}>{c.name}</option>
					{/each}
				</optgroup>
			{:else}
				{#each categories.list as c (c.id)}
					<option value={c.id}>{c.name}</option>
				{/each}
			{/if}
		</select>
	</label>
	<label class="field">
		<span>{receipts ? 'Račun od' : 'Iznos od'}</span>
		<input bind:value={form.min} inputmode="decimal" placeholder="din" />
	</label>
	<label class="field">
		<span>{receipts ? 'Račun do' : 'Iznos do'}</span>
		<input bind:value={form.max} inputmode="decimal" placeholder="din" />
	</label>
	<div class="field">
		<span>Od datuma</span>
		<DateField value={form.from} onchange={(v) => (form.from = v)} label="Od datuma" max={form.to} />
	</div>
	<div class="field">
		<span>Do datuma</span>
		<DateField value={form.to} onchange={(v) => (form.to = v)} label="Do datuma" min={form.from} />
	</div>
	<!-- Beside Redosled, so the amounts and the dates stay in pairs. -->
	{#if shared}
		<label class="field">
			<span>Član</span>
			<select bind:value={form.owner}>
				<option value="">Svi</option>
				{#each session.household?.members ?? [] as m (m.user_id)}
					<option value={m.user_id}>{m.you ? `${m.display_name} (vi)` : m.display_name}</option>
				{/each}
			</select>
		</label>
	{/if}
	<label class="field">
		<span>Redosled</span>
		<select bind:value={form.sort}>
			<option value="">Najnovije</option>
			<option value="oldest">Najstarije</option>
			<option value="total_desc">Najskuplje</option>
			<option value="total_asc">Najjeftinije</option>
		</select>
	</label>
	<div class="row buttons">
		<button class="btn primary">Primeni</button>
		{#if activeCount(applied) || applied.sort}
			<button type="button" class="btn ghost" onclick={() => onapply(noFilters())}>Poništi</button>
		{/if}
	</div>
</form>

<style>
	.filters {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 12px;
		margin-bottom: 16px;
	}

	.wide {
		grid-column: span 2;
	}

	.buttons {
		grid-column: 1 / -1;
	}

	@media (max-width: 720px) {
		.filters {
			display: none;
			grid-template-columns: 1fr 1fr;
		}

		.filters.open {
			display: grid;
		}
	}
</style>
