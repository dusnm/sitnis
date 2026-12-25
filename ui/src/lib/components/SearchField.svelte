<script lang="ts">
	// The search field in the top bar on a computer: suggestions as you
	// type (merchants, item names, categories), arrow keys to pick, Enter
	// to open. Ctrl+K (⌘K) or / puts the cursor in it.
	//
	// With full, the Pretraga page (a phone's bottom bar): the field and,
	// under it, the guide or the suggestions, always showing. What was
	// typed comes back with Back from a page it opened.
	import ShopTile from '#lib/components/ShopTile.svelte';
	import FolderTree from '@lucide/svelte/icons/folders';
	import Package from '@lucide/svelte/icons/package';
	import Receipt from '@lucide/svelte/icons/receipt';
	import Search from '@lucide/svelte/icons/search';
	import Store from '@lucide/svelte/icons/store';
	import Tag from '@lucide/svelte/icons/tag';
	import X from '@lucide/svelte/icons/x';
	import { goto, replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { ApiError, get } from '#lib/api.ts';
	import { viewCurrency } from '#lib/view.svelte.ts';
	import {
		MAX_SEARCH,
		hasPrice,
		move,
		opensSearch,
		searchable,
		suggestions,
		type SearchResults,
		type SuggestionKind
	} from '#lib/search.ts';

	const icons: Record<SuggestionKind, typeof Search> = {
		all: Search,
		merchants: Store,
		merchant: Store,
		item: Package,
		expense: Receipt,
		category: Tag,
		group: FolderTree
	};

	// A Mac says ⌘K, everything else Ctrl K.
	const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);

	let { full = false }: { full?: boolean } = $props();
	// Fixed for a field's life: the page one is a page of its own.
	const fullPage = untrack(() => full);

	let q = $state(fullPage ? (page.state.searchQuery ?? '') : '');
	let results = $state<SearchResults | null>(null);
	// What results are for, so an older answer can't replace a newer one.
	let resultsFor = $state('');
	let loading = $state(false);
	// The server couldn't read the amount (>3000 <1000, =3000 ~2000, …).
	let unreadable = $state(false);
	let failed = $state(false);
	let open = $state(fullPage);
	let activeIndex = $state(0);
	let input = $state<HTMLInputElement>();
	let box = $state<HTMLElement>();

	// The panel is wider than the field and centred under it, moved in
	// where that would cross the window's edge (the field is off-centre in
	// a narrow window). Left of the field, in px; measured on opening and
	// when the window changes size.
	const PANEL_W = 760;
	const EDGE = 16;
	let panelLeft = $state(0);
	let panelWidth = $state(PANEL_W);
	// The field's height over the panel, for the glow to run on from the
	// field into the panel as one.
	let fieldHeight = $state(0);
	function place() {
		if (!box) return;
		const r = box.getBoundingClientRect();
		const vw = document.documentElement.clientWidth;
		const w = Math.max(r.width, Math.min(PANEL_W, vw - 2 * EDGE));
		const left = Math.min(Math.max(r.left + r.width / 2 - w / 2, EDGE), vw - EDGE - w);
		panelWidth = w;
		panelLeft = left - r.left;
	}
	$effect(() => {
		if (open && !full) place();
	});

	// The page puts the cursor in the field (on iOS the keyboard waits for
	// a tap).
	$effect(() => {
		if (full) input?.focus();
	});

	// The panel is showing: the guide, or what was found for the query.
	const shown = $derived(open && (!q.trim() || !!searchable(q)));
	const list = $derived(resultsFor === searchable(q) ? suggestions(q, results) : []);
	const nothing = $derived(!!searchable(q) && resultsFor === searchable(q) && !loading && !failed && list.length === 0);

	// Ask once typing pauses; the latest answer wins.
	let timer: ReturnType<typeof setTimeout> | undefined;
	let asked = 0;
	$effect(() => {
		const s = searchable(q);
		const currency = viewCurrency();
		clearTimeout(timer);
		failed = false;
		unreadable = false;
		if (!s) {
			results = null;
			resultsFor = '';
			loading = false;
			return;
		}

		loading = true;
		timer = setTimeout(async () => {
			const n = ++asked;
			try {
				const r = await get<SearchResults>('/search', { query: { q: s, currency } });
				if (n !== asked) return;
				results = r.data;
				resultsFor = s;
				activeIndex = 0;
			} catch (err) {
				if (n !== asked) return;
				if (err instanceof ApiError && err.status === 422 && hasPrice(s)) unreadable = true;
				else failed = true;
			} finally {
				if (n === asked) loading = false;
			}
		}, 180);

		return () => clearTimeout(timer);
	});

	// A page opening closes the list and clears the field (the page one
	// goes away with its page).
	$effect(() => {
		page.url.href;
		if (!full) close(true);
	});

	function close(clear = false) {
		open = full;
		activeIndex = 0;
		if (clear) q = '';
	}

	function choose(href: string) {
		// Kept with this page's history entry, for Back.
		if (full) replaceState('', { searchQuery: q });
		close(true);
		input?.blur();
		goto(href);
	}

	function keydown(e: KeyboardEvent) {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			if (!list.length) return;
			e.preventDefault();
			open = true;
			activeIndex = move(activeIndex, e.key === 'ArrowDown' ? 1 : -1, list.length);
		} else if (e.key === 'Enter') {
			const s = searchable(q);
			if (!s) return;
			e.preventDefault();
			// Before the answer is in, Enter still finds every item; an amount
			// needs the answer, which says how it was read.
			const href = list[activeIndex]?.href ?? (hasPrice(s) ? undefined : `/items?${new URLSearchParams({ q: s })}`);
			if (href) choose(href);
		} else if (e.key === 'Escape') {
			if (full) {
				if (q) q = '';
				else history.back();
			} else if (open && q) {
				e.preventDefault();
				open = false;
			} else {
				close(true);
				input?.blur();
			}
		}
	}

	// Ctrl+K, ⌘K or / from anywhere on the page.
	function shortcut(e: KeyboardEvent) {
		const t = e.target as HTMLElement | null;
		const typing = !!t && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName));
		if (full || !input || !opensSearch(e, typing)) return;
		// Not when it's hidden (a phone's top bar has no room for it).
		if (!input.offsetParent) return;
		e.preventDefault();
		input.focus();
		input.select();
	}

	// The guide's examples, shown while the field is empty; a click tries one.
	const byAmount = [
		['>3000', 'preko 3.000'],
		['>=3000', '3.000 i više'],
		['<3000', 'ispod 3.000'],
		['<=3000', 'do 3.000'],
		['=3000', 'tačno 3.000'],
		['~3000', 'oko 3.000 (±10%)'],
		['1000-3000', 'od 1.000 do 3.000']
	] as const;
	const together = [
		['lidl >3000', 'računi iz Lidla preko 3.000'],
		['kafa ~500', 'kafa oko 500'],
		['>1000 <3000', 'između 1.000 i 3.000']
	] as const;

	function example(text: string) {
		q = text;
		open = true;
		input?.focus();
	}

	function outside(e: PointerEvent) {
		if (!full && open && box && !box.contains(e.target as Node)) open = false;
	}
</script>

<svelte:window onkeydown={shortcut} onresize={() => open && !full && place()} />
<svelte:document onpointerdown={outside} />

<div class="search" class:full bind:this={box} role="search" style:--lift={`${fieldHeight}px`}>
	<!-- With the panel showing, the field widens to it and the two read as
	     one card: the field its top, the panel the rest. -->
	<div
		class="field"
		class:merged={shown && !full}
		bind:offsetHeight={fieldHeight}
		style:left={shown && !full ? `${panelLeft}px` : undefined}
		style:width={shown && !full ? `${panelWidth}px` : undefined}
	>
		<Search class="glass" size={18} aria-hidden="true" />
		<input
			bind:this={input}
			bind:value={q}
			type="search"
			placeholder={full ? 'Prodavci, stavke, iznosi…' : 'Pretražite prodavce, stavke, iznose…'}
			enterkeyhint="search"
			aria-label="Pretraga"
			aria-describedby={open && !q.trim() ? 'search-guide' : undefined}
			autocomplete="off"
			spellcheck="false"
			maxlength={MAX_SEARCH}
			role="combobox"
			aria-expanded={open && list.length > 0}
			aria-controls="search-list"
			aria-autocomplete="list"
			aria-activedescendant={open && list.length ? `search-option-${activeIndex}` : undefined}
			onfocus={() => (open = true)}
			oninput={() => (open = true)}
			onkeydown={keydown}
		/>
		{#if q && full}
			<button type="button" class="clear" aria-label="Obriši" onpointerdown={(e) => e.preventDefault()} onclick={() => (q = '')}>
				<X size={18} aria-hidden="true" />
			</button>
		{:else if !q && !full}
			<kbd aria-hidden="true">{mac ? '⌘K' : 'Ctrl K'}</kbd>
		{/if}
	</div>

	{#if open && !q.trim()}
		<div class="panel card guide" style:left={full ? undefined : `${panelLeft}px`} style:width={full ? undefined : `${panelWidth}px`} id="search-guide" aria-label="Kako se pretražuje">
			<div class="cols">
				<div class="col">
					<section>
						<p class="section">Po nazivu</p>
						<div class="examples">
							{@render exampleRow('čokolada', 'prodavci, stavke i kategorije s tim u imenu')}
						</div>
						<p class="hint">Velika slova i kvačice nisu važni: <code>c</code> nalazi i č i ć, <code>dj</code> nalazi đ.</p>
					</section>

					<section>
						<p class="section">Zajedno</p>
						<div class="examples">
							{#each together as [code, meaning] (code)}{@render exampleRow(code, meaning)}{/each}
						</div>
					</section>
				</div>

				<section class="col">
					<p class="section">Po iznosu, u {viewCurrency()}</p>
					<div class="examples">
						{#each byAmount as [code, meaning] (code)}{@render exampleRow(code, meaning)}{/each}
					</div>
					<p class="hint">Iznos može i kao 3.000 ili 3.000,50. Računi u drugim valutama se porede po vrednosti u dinarima na dan računa (srednji kurs NBS).</p>
				</section>
			</div>

			{#if !full}{@render keys()}{/if}
		</div>
	{:else if open && searchable(q)}
		<div class="panel card" style:left={full ? undefined : `${panelLeft}px`} style:width={full ? undefined : `${panelWidth}px`}>
			{#if list.length}
				<ul id="search-list" role="listbox" aria-label="Predlozi">
					{#each list as s, i (s.kind + s.href)}
						{#if s.section && s.section !== list[i - 1]?.section}
							<li class="section" role="presentation">{s.section}</li>
						{/if}
						{@const Icon = icons[s.kind]}
						<!-- The keys are the field's (arrows, Enter): as in any combobox, the
						     options themselves never take focus. -->
						<!-- svelte-ignore a11y_click_events_have_key_events -->
						<li
							id="search-option-{i}"
							role="option"
							aria-selected={i === activeIndex}
							class:active={i === activeIndex}
							onpointerenter={() => (activeIndex = i)}
							onpointerdown={(e) => e.preventDefault()}
							onclick={() => choose(s.href)}
						>
							{#if s.logo}
								<ShopTile merchant={s.label} logo={s.logo} size={34} />
							{:else}
								<span class="tile"><Icon size={18} aria-hidden="true" /></span>
							{/if}
							<span class="text">
								<span class="label">{s.label}</span>
								{#if s.detail}<span class="detail">{s.detail}</span>{/if}
							</span>
							{#if i === activeIndex && !full}<kbd class="go" aria-hidden="true">Enter</kbd>{/if}
						</li>
					{/each}
				</ul>
			{:else if unreadable}
				<p class="note">Ovaj iznos ne razumem. Probajte &gt;3000, &lt;3000, =3000, ~3000 ili 1000-3000.</p>
			{:else if failed}
				<p class="note">Pretraga trenutno ne radi. Pokušajte ponovo za koji trenutak.</p>
			{:else if nothing}
				<p class="note">
					{hasPrice(searchable(q))
						? `Nema računa ni stavki za „${searchable(q)}“.`
						: `Nema prodavaca, stavki ni kategorija sa „${searchable(q)}“.`}
				</p>
			{:else}
				<p class="note" aria-live="polite">Tražim…</p>
			{/if}
			{#if !full && list.length}{@render keys()}{/if}
		</div>
	{/if}
</div>

<!-- An example: the whole row puts its code in the field. -->
{#snippet exampleRow(code: string, meaning: string)}
	<button type="button" class="ex" onpointerdown={(e) => e.preventDefault()} onclick={() => example(code)}>
		<code>{code}</code>
		<span>{meaning}</span>
	</button>
{/snippet}

{#snippet keys()}
	<p class="keys">
		<span><kbd>↑</kbd><kbd>↓</kbd> biranje</span>
		<span><kbd>Enter</kbd> otvaranje</span>
		<span><kbd>Esc</kbd> zatvaranje</span>
	</p>
{/snippet}

<style>
	.search {
		position: relative;
		flex: 1 1 auto;
		min-width: 0;
		max-width: 520px;
		/* Kept when the field lifts out over the panel. */
		height: 40px;
		margin: 0 auto;
	}

	.field {
		position: relative;
		height: 40px;
	}

	/* Over the bar, the size and place of the panel below it: the card's
	   top, the field in it a pill as on the bar, at the same height (the
	   card's border and padding above it). Its colours are the bar's
	   recipe on the card: text over a faint wash of text. */
	.field.merged {
		position: absolute;
		top: -13px;
		z-index: 21;
		height: auto;
		padding: 12px 12px 0;
		border: 1px solid var(--border);
		border-bottom: 0;
		border-radius: var(--radius) var(--radius) 0 0;
		background: radial-gradient(circle var(--glow-r) at 0 0, var(--glow), transparent 60%), var(--surface);
	}

	/* The headline cards' soft glow of the accent from the corner: the
	   field's corner, run on into the panel below it as one card. */
	.search {
		--glow: light-dark(color-mix(in srgb, var(--accent) 9%, transparent), color-mix(in srgb, var(--accent) 12%, transparent));
		--glow-r: 900px;
	}

	.merged input {
		border-color: color-mix(in srgb, var(--text) 18%, transparent);
		background: color-mix(in srgb, var(--text) 8%, transparent);
		color: var(--text);
	}

	.merged input:hover {
		background: color-mix(in srgb, var(--text) 12%, transparent);
	}

	/* As unfocused: the open card shows where typing goes. */
	.merged input:focus-visible {
		outline: none;
	}

	.merged input::placeholder,
	.search .merged :global(.glass),
	.merged kbd {
		color: var(--muted);
	}

	/* Placed on the pill, not on the card around it. */
	.search .merged :global(.glass) {
		left: 24px;
		top: calc(50% + 6px);
	}

	.merged kbd {
		right: 24px;
		top: calc(50% + 6px);
		border-color: color-mix(in srgb, var(--text) 22%, transparent);
	}

	.search :global(.glass) {
		position: absolute;
		left: 12px;
		top: 50%;
		transform: translateY(-50%);
		color: var(--bar-muted);
		pointer-events: none;
	}

	input {
		width: 100%;
		height: 40px;
		padding: 0 72px 0 40px;
		border: 1px solid color-mix(in srgb, var(--bar-text) 18%, transparent);
		border-radius: 999px;
		background: color-mix(in srgb, var(--bar-text) 8%, transparent);
		color: var(--bar-text);
		font: inherit;
	}

	input::placeholder {
		color: var(--bar-muted);
		opacity: 1;
	}

	input:hover {
		background: color-mix(in srgb, var(--bar-text) 12%, transparent);
	}

	input:focus-visible {
		outline: 2px solid var(--bar-active);
		outline-offset: 1px;
	}

	/* The browser's own clear button doesn't follow the bar's colours. */
	input::-webkit-search-cancel-button {
		display: none;
	}

	kbd {
		position: absolute;
		right: 12px;
		top: 50%;
		transform: translateY(-50%);
		padding: 2px 6px;
		border: 1px solid color-mix(in srgb, var(--bar-text) 22%, transparent);
		border-radius: 6px;
		color: var(--bar-muted);
		font: inherit;
		font-size: 0.75rem;
		pointer-events: none;
	}

	/* left and width come from place(); the field above is the card's top. */
	.panel {
		position: absolute;
		top: 100%;
		z-index: 20;
		border-top: 0;
		border-radius: 0 0 var(--radius) var(--radius);
		max-height: min(72vh, 600px);
		overflow-y: auto;
		padding: 8px 12px 0;
		background: radial-gradient(circle var(--glow-r) at 0 calc(-1 * var(--lift, 0px)), var(--glow), transparent 60%), var(--surface);
		color: var(--text);
		/* Floating over the page, as the dialogs do. */
		box-shadow:
			0 18px 40px rgb(0 0 0 / 20%),
			0 2px 8px rgb(0 0 0 / 8%);
	}

	ul {
		margin: 0;
		padding: 0 0 8px;
		list-style: none;
	}

	/* Headings as in the shortcut map: small, muted, in capitals. */
	.section {
		margin: 0 0 8px;
		color: var(--muted);
		font-size: 0.75rem;
		font-weight: 600;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}

	li.section {
		margin: 0;
		padding: 14px 8px 6px;
	}

	[role='option'] {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 8px;
		border-radius: var(--radius-sm);
		cursor: pointer;
	}

	/* The kind's icon on a tile, like the shop's initial in the lists. */
	.tile {
		flex: none;
		display: grid;
		place-items: center;
		width: 34px;
		height: 34px;
		border-radius: 10px;
		background: var(--surface-2);
		color: var(--muted);
	}

	[role='option'].active {
		background: var(--accent-soft);
	}

	[role='option'].active .tile {
		background: color-mix(in srgb, var(--accent) 16%, var(--surface));
		color: var(--accent);
	}

	.text {
		display: grid;
		gap: 1px;
		flex: 1;
		min-width: 0;
	}

	.label,
	.detail {
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}

	.label {
		font-weight: 550;
	}

	.detail {
		color: var(--muted);
		font-size: 0.85rem;
	}

	/* Key caps, as in the shortcut map. */
	.panel kbd {
		position: static;
		transform: none;
		display: inline-block;
		min-width: 1.9em;
		padding: 1px 6px;
		border: 1px solid var(--border);
		border-bottom-width: 2px;
		border-radius: 6px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-size: 0.75rem;
		font-weight: 600;
		line-height: 1.5;
		text-align: center;
	}

	.go {
		flex: none;
	}

	.guide {
		padding: 16px 16px 0;
	}

	/* Side by side: by name and together on the left, by amount on the
	   right. */
	.guide .cols {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 20px;
		align-items: start;
		padding-bottom: 16px;
	}

	.guide .col {
		display: grid;
		gap: 20px;
		min-width: 0;
	}

	/* The examples: a list on its own surface, one row each, the whole
	   row a button that fills the field. */
	.examples {
		display: grid;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--surface-2);
		overflow: hidden;
	}

	.ex {
		display: flex;
		align-items: center;
		gap: 12px;
		width: 100%;
		padding: 8px 12px;
		border: 0;
		background: none;
		color: var(--muted);
		font: inherit;
		font-size: 0.875rem;
		text-align: left;
		cursor: pointer;
	}

	.ex + .ex {
		border-top: 1px solid var(--border);
	}

	.ex:hover,
	.ex:focus-visible {
		background: var(--accent-soft);
		color: var(--text);
	}

	.ex:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}

	.ex code {
		flex: none;
		min-width: 6.5em;
		color: var(--text);
		font-size: 0.8125rem;
		font-weight: 600;
	}

	.ex:hover code,
	.ex:focus-visible code {
		color: var(--accent);
	}

	.guide .hint {
		margin: 8px 2px 0;
		color: var(--muted);
		font-size: 0.85rem;
		line-height: 1.55;
	}

	.hint code {
		padding: 1px 5px;
		border-radius: 5px;
		background: var(--surface-2);
		color: var(--text);
		font-size: 0.8125rem;
	}

	/* The keys, at the card's foot. */
	.keys {
		position: sticky;
		bottom: 0;
		display: flex;
		flex-wrap: wrap;
		gap: 8px 18px;
		margin: 0 -12px;
		padding: 10px 16px 12px;
		border-top: 1px solid var(--border);
		background: var(--surface);
		color: var(--muted);
		font-size: 0.8125rem;
	}

	.guide .keys {
		margin: 0 -16px;
	}

	.keys > span {
		display: inline-flex;
		align-items: center;
		gap: 4px;
	}

	.note {
		margin: 0;
		padding: 18px 8px 20px;
		color: var(--muted);
		text-align: center;
	}

	/* The Pretraga page: the field on the page (in the card colours, as on
	   the card above), the guide or suggestions in a card under it. */
	.search.full {
		max-width: none;
		height: auto;
		margin: 0;
	}

	.full .field {
		height: 44px;
	}

	.full input {
		height: 44px;
		padding-right: 44px;
		border-color: color-mix(in srgb, var(--text) 18%, transparent);
		background: color-mix(in srgb, var(--text) 8%, transparent);
		color: var(--text);
	}

	.full input:focus-visible {
		outline-color: var(--accent);
	}

	.full input::placeholder,
	.search.full :global(.glass) {
		color: var(--muted);
	}

	.clear {
		position: absolute;
		right: 4px;
		top: 50%;
		transform: translateY(-50%);
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		padding: 0;
		border: 0;
		border-radius: 999px;
		background: none;
		color: var(--muted);
		cursor: pointer;
	}

	.full .panel {
		position: static;
		background: radial-gradient(circle at 0 0, var(--glow), transparent 60%), var(--surface);
		margin-top: 12px;
		max-height: none;
		overflow: visible;
		border-top: 1px solid var(--border);
		border-radius: var(--radius);
		box-shadow: none;
	}

	/* Fingers, not a pointer: taller rows. */
	.full [role='option'] {
		padding: 11px 10px;
	}

	.full .panel {
		padding: 8px 12px;
	}

	.full .guide {
		padding: 16px;
	}

	.full .guide .cols {
		padding-bottom: 0;
	}

	@media (max-width: 720px) {
		.full .guide .cols {
			grid-template-columns: 1fr;
		}
	}
</style>
