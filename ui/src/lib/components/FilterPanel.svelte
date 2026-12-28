<script lang="ts">
	import Picker from '#lib/components/Picker.svelte';
	// The filters of Računi and Stavke (see filters.ts). The form edits a
	// copy of the applied filters; Primeni applies it. On phones it shows
	// only when open (the header's Filteri button).
	import { categoryOptions, groupOptions } from '#lib/categories.svelte.ts';
	import { categoryColor } from '#lib/colors.ts';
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
		<Picker
			title={receipts ? 'Stavka iz kategorije' : 'Kategorija'}
			bind:value={form.category}
			options={[
				{ value: '', label: 'Sve' },
				{ value: UNCATEGORIZED, label: 'Bez kategorije', color: categoryColor(null) },
				...groupOptions().map((o) => ({ ...o, value: GROUP + o.value, label: `${o.label} (cela grupa)`, group: 'Grupe' })),
				...categoryOptions().slice(1)
			]}
			searchable
		/>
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
			<Picker
				title="Član"
				bind:value={form.owner}
				options={[
					{ value: '', label: 'Svi' },
					...(session.household?.members ?? []).map((m) => ({ value: m.user_id, label: m.you ? `${m.display_name} (vi)` : m.display_name }))
				]}
			/>
		</label>
	{/if}
	{#if !receipts}
		<label class="field">
			<span>Ko je platio</span>
			<Picker
				title="Ko je platio"
				bind:value={form.outside}
				options={[
					{ value: '', label: 'Sve stavke' },
					{ value: 'counted', label: 'Samo što se računa' },
					{ value: 'outside', label: 'Samo što su platili drugi' }
				]}
			/>
		</label>
	{/if}
	<label class="field">
		<span>Redosled</span>
		<Picker
			title="Redosled"
			bind:value={form.sort}
			options={[
				{ value: '', label: 'Najnovije' },
				{ value: 'oldest', label: 'Najstarije' },
				{ value: 'total_desc', label: 'Najskuplje' },
				{ value: 'total_asc', label: 'Najjeftinije' }
			]}
		/>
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
