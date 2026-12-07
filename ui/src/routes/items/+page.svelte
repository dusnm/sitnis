<script lang="ts">
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get, put } from '#lib/api.ts';
	import { categories } from '#lib/categories.svelte.ts';
	import CategorySelect from '#lib/components/CategorySelect.svelte';
	import DateField from '#lib/components/DateField.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ExpensesHeader from '#lib/components/ExpensesHeader.svelte';
	import Money from '#lib/components/Money.svelte';
	import { count, date, fromLocalInput, money, parseMoney, quantity } from '#lib/format.ts';
	import { memberName } from '#lib/members.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import { canShareFiles, saveFile, shareFile } from '#lib/files.ts';
	import { reportCurrency } from '#lib/view.svelte.ts';
	import type { ItemDetails, PageMeta } from '#lib/types.ts';

	const PAGE = 20;
	const UNCATEGORIZED = 'none';
	// A category filter of "group:<id>" is every category in that group.
	const GROUP = 'group:';
	const NO_MATCH = '00000000-0000-0000-0000-000000000000';

	function categoryIDs(category: string): string[] | undefined {
		if (!category || category === UNCATEGORIZED) return undefined;
		if (!category.startsWith(GROUP)) return [category];
		const group = category.slice(GROUP.length);
		const ids = categories.list.filter((c) => c.group_id === group).map((c) => c.id);
		return ids.length ? ids : [NO_MATCH];
	}

	// The filters live in the URL, so a filtered list can be bookmarked and
	// survives a reload. Amounts are in dinars there, dates are YYYY-MM-DD.
	interface Filters {
		q: string;
		merchant: string;
		category: string;
		owner: string;
		min: string;
		max: string;
		from: string;
		to: string;
		sort: string;
	}

	const KEYS: Record<keyof Filters, string> = {
		q: 'q',
		merchant: 'merchant',
		category: 'category',
		owner: 'owner',
		min: 'min',
		max: 'max',
		from: 'from',
		to: 'to',
		sort: 'sort'
	};

	function readFilters(sp: { get(name: string): string | null }): Filters {
		const f = {} as Filters;
		for (const [k, name] of Object.entries(KEYS)) f[k as keyof Filters] = sp.get(name) ?? '';
		return f;
	}

	const applied = $derived(readFilters(page.url.searchParams));
	const offset = $derived(Math.max(0, Number(page.url.searchParams.get('offset')) || 0));

	// The form's copy, reset whenever the URL changes.
	let form = $state<Filters>(readFilters(new URLSearchParams()));
	$effect(() => {
		form = { ...applied };
	});

	let items = $state<ItemDetails[]>([]);
	let meta = $state<PageMeta | null>(null);
	let loading = $state(true);
	let error = $state('');
	let saving = $state<string | null>(null);
	let showFilters = $state(false);

	// Days are Belgrade days, like the dates shown in the list.
	function dayStart(d: string): string | undefined {
		return d ? fromLocalInput(d) : undefined;
	}

	function nextDayStart(d: string): string | undefined {
		if (!d) return undefined;
		const next = new Date(`${d}T00:00:00Z`);
		next.setUTCDate(next.getUTCDate() + 1);
		return fromLocalInput(next.toISOString().slice(0, 10));
	}

	function toPara(s: string): number | undefined {
		const v = s ? parseMoney(s) : null;
		return v === null ? undefined : v;
	}

	// The API's filters for the applied ones (also the export's).
	function filterQuery(f: Filters) {
		return {
			q: f.q || undefined,
			merchant: f.merchant || undefined,
			category_id: categoryIDs(f.category),
			uncategorized: f.category === UNCATEGORIZED ? true : undefined,
			owner_id: f.owner || undefined,
			min_total: toPara(f.min),
			max_total: toPara(f.max),
			from: dayStart(f.from),
			to: nextDayStart(f.to),
			sort: f.sort || undefined
		};
	}

	$effect(() => {
		const f = applied;
		const off = offset;
		loading = true;
		error = '';

		const query = { ...filterQuery(f), limit: PAGE, offset: off || undefined };

		let cancelled = false;
		get<ItemDetails[]>('/items', { query })
			.then(({ data, meta: m }) => {
				if (cancelled) return;
				items = data;
				meta = m ?? null;
			})
			.catch((err) => {
				if (!cancelled) error = message(err);
			})
			.finally(() => {
				if (!cancelled) loading = false;
			});

		return () => (cancelled = true);
	});

	function go(f: Filters, off = 0) {
		const sp = new URLSearchParams();
		for (const [k, name] of Object.entries(KEYS)) {
			const v = f[k as keyof Filters].trim();
			if (v) sp.set(name, v);
		}

		if (off) sp.set('offset', String(off));
		const qs = sp.toString();
		goto(qs ? `?${qs}` : page.url.pathname, { reset: off !== offset });
	}

	function apply(e: SubmitEvent) {
		e.preventDefault();
		go(form);
	}

	function clear() {
		go(readFilters(new URLSearchParams()));
	}

	const active = $derived(Object.entries(applied).filter(([k, v]) => v && k !== 'sort').length);

	// Every item matching the filters, as a spreadsheet: downloaded, or
	// on phones handed to the share sheet.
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
	let formatsOpen = $state(false);
	let exportMenu = $state<HTMLElement>();

	function pick(f: Format) {
		format = f;
		formatsOpen = false;
		try {
			localStorage.setItem(FORMAT_KEY, f);
		} catch {
			// Private mode: the choice lasts for the visit.
		}
		exportItems(f);
	}

	// The format menu closes on a click outside it and on Escape.
	function outside(e: PointerEvent) {
		if (formatsOpen && exportMenu && !exportMenu.contains(e.target as Node)) formatsOpen = false;
	}

	function escape(e: KeyboardEvent) {
		if (formatsOpen && e.key === 'Escape') formatsOpen = false;
	}

	async function exportItems(format: Format) {
		exporting = format;
		error = '';
		try {
			const query = { ...filterQuery(applied), format, convert_to: reportCurrency() };
			const { data } = await get<Blob>('/items/export', { query, blob: true });
			const day = new Date().toLocaleDateString('en-CA', { timeZone: 'Europe/Belgrade' });
			const file = new File([data], `sitnis-stavke-${day}.${format}`, { type: FORMATS[format].type });
			if (canShareFiles(file.type)) await shareFile(file, 'Sitniš: stavke');
			else saveFile(file);
		} catch (err) {
			error = message(err);
		} finally {
			exporting = null;
		}
	}

	async function setCategory(it: ItemDetails, categoryID: string) {
		saving = it.id;
		try {
			await put(`/items/${it.id}/category`, { category_id: categoryID || null });
			it.category_id = categoryID || undefined;
			it.category_name = categories.list.find((c) => c.id === categoryID)?.name;
			it.category_source = 'user';
		} catch (err) {
			error = message(err);
		} finally {
			saving = null;
		}
	}

	const shared = $derived((session.household?.members.length ?? 0) > 1);
	const total = $derived(meta?.total ?? 0);
	const pages = $derived(Math.max(1, Math.ceil(total / PAGE)));
	const current = $derived(Math.floor(offset / PAGE) + 1);
</script>

<svelte:window onpointerdown={outside} onkeydown={escape} />

<svelte:head><title>Stavke · Troškovi · Sitniš</title></svelte:head>

<ExpensesHeader view="items">
	{#snippet extra()}
		<div class="export" bind:this={exportMenu}>
			<div class="split" role="group" aria-label="Preuzmi stavke">
				<button
					class="btn small"
					disabled={!active || !!exporting}
					title={active
						? `Sve stavke za ove filtere, kao ${FORMATS[format].label}`
						: 'Izaberite filtere da biste preuzeli stavke'}
					aria-label={`Preuzmi .${format}`}
					onclick={() => exportItems(format)}
				>
					{#if exporting}<span class="spinner"></span>{:else}<svg class="icon" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M8 2v8m-3.5-3.5L8 10l3.5-3.5M3 13h10" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>{/if}
					<span class="label">Preuzmi <span class="ext">.{format}</span></span>
				</button>
				<button
					class="btn small more"
					disabled={!active || !!exporting}
					aria-haspopup="menu"
					aria-expanded={formatsOpen}
					aria-label="Izaberi format"
					onclick={() => (formatsOpen = !formatsOpen)}
				>
					<svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true"><path d="M2.5 4.5 6 8l3.5-3.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
				</button>
			</div>
			<!-- Phones: one icon, the menu downloads. -->
			<button
				class="btn small phone"
				disabled={!active || !!exporting}
				aria-haspopup="menu"
				aria-expanded={formatsOpen}
				aria-label="Preuzmi stavke"
				title={active ? 'Preuzmi stavke' : 'Izaberite filtere da biste preuzeli stavke'}
				onclick={() => (formatsOpen = !formatsOpen)}
			>
				{#if exporting}<span class="spinner"></span>{:else}<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M8 2v8m-3.5-3.5L8 10l3.5-3.5M3 13h10" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>{/if}
			</button>
			{#if formatsOpen}
				<div class="menu card" role="menu">
					{#each Object.entries(FORMATS) as [f, info] (f)}
						<button class="btn ghost small" role="menuitemradio" aria-checked={f === format} onclick={() => pick(f as Format)}>
							<span class="check" aria-hidden="true">{f === format ? '✓' : ''}</span>
							{info.label}
						</button>
					{/each}
				</div>
			{/if}
		</div>
		<button class="btn small filters-toggle" onclick={() => (showFilters = !showFilters)} aria-expanded={showFilters}>
			Filteri{#if active}&nbsp;<span class="badge">{active}</span>{/if}
		</button>
	{/snippet}
</ExpensesHeader>

<form class="card filters" class:open={showFilters} onsubmit={apply}>
	<label class="field wide">
		<span>Naziv</span>
		<input type="search" bind:value={form.q} placeholder="npr. mleko" />
	</label>
	<label class="field">
		<span>Prodavac</span>
		<input type="search" bind:value={form.merchant} placeholder="npr. Maxi" />
	</label>
	<label class="field">
		<span>Kategorija</span>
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
	{#if shared}
		<label class="field">
			<span>Dodao/la</span>
			<select bind:value={form.owner}>
				<option value="">Svi</option>
				{#each session.household?.members ?? [] as m (m.user_id)}
					<option value={m.user_id}>{m.you ? `${m.display_name} (ti)` : m.display_name}</option>
				{/each}
			</select>
		</label>
	{/if}
	<label class="field">
		<span>Iznos od</span>
		<input bind:value={form.min} inputmode="decimal" placeholder="din" />
	</label>
	<label class="field">
		<span>Iznos do</span>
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
		{#if active || applied.sort}<button type="button" class="btn ghost" onclick={clear}>Poništi</button>{/if}
	</div>
</form>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if loading && !items.length}
	<Skeleton count={6} />
{:else if !items.length && !error}
	<div class="card">
		<EmptyState title={active ? 'Nema stavki za ove filtere' : 'Još nema stavki'}>
			{#if active}Probajte šire filtere.{:else}Stavke se pojavljuju kada skenirate račun.{/if}
		</EmptyState>
	</div>
{:else}
	<p class="small muted count">
		{count(total, 'stavka', 'stavke', 'stavki')}
		{#if loading}<span class="spinner"></span>{/if}
	</p>
	<ul class="list card flush" class:dim={loading}>
		{#each items as it (it.id)}
			<li class="item">
				<div class="what">
					<div class="name">{it.name}</div>
					<div class="small muted">
						<a href={`/expenses/${it.expense_id}`}>{it.merchant.name || 'Račun'}</a>
						· {date(it.issued_at)}
						· {quantity(it.quantity_milli)} ×
						{#if shared}· {memberName(session.household, it.owner_id)}{/if}
					</div>
				</div>
				<CategorySelect
					value={it.category_id}
					source={it.category_source}
					disabled={saving === it.id}
					onchange={(c) => setCategory(it, c)}
				/>
				<div class="num amount"><Money amount={it.total} currency={it.currency} /></div>
			</li>
		{/each}
	</ul>

	{#if pages > 1}
		<nav class="row pager" aria-label="Strane">
			<button class="btn small" disabled={current <= 1 || loading} onclick={() => go(applied, offset - PAGE)}>← Prethodna</button>
			<span class="small muted">Strana {current} od {pages}</span>
			<button class="btn small" disabled={current >= pages || loading} onclick={() => go(applied, offset + PAGE)}>Sledeća →</button>
		</nav>
	{/if}
{/if}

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

	.filters-toggle {
		display: none;
	}

	.count {
		margin: 0 0 var(--space);
	}

	/* The download: one button in two parts, the format menu under the
	   second. Greyed out until a filter narrows the items. */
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

	.phone {
		display: none;
	}

	.phone:disabled {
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

	.flush {
		padding: 0;
	}

	.dim {
		opacity: 0.6;
	}

	.item {
		display: grid;
		grid-template-columns: 1fr auto auto;
		gap: 12px;
		align-items: center;
		padding: 10px var(--space);
	}

	.what {
		min-width: 0;
	}

	.name {
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.amount {
		font-weight: 600;
		text-align: right;
		min-width: 90px;
	}

	.pager {
		justify-content: center;
		margin-top: 16px;
	}

	@media (max-width: 720px) {
		.filters-toggle {
			display: inline-flex;
			padding: 0 8px;
		}

		/* Only an icon beside the switch on phones. */
		.split {
			display: none;
		}

		.phone {
			display: inline-flex;
			padding: 0 9px;
		}

		.filters {
			display: none;
			grid-template-columns: 1fr 1fr;
		}

		.filters.open {
			display: grid;
		}

		.item {
			grid-template-columns: 1fr auto;
		}

		.item :global(.cat) {
			grid-column: 1 / -1;
			order: 3;
		}
	}
</style>
