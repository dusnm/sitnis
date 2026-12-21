<script lang="ts">
	// The search field in the top bar on a computer: suggestions as you
	// type (merchants, item names, categories), arrow keys to pick, Enter
	// to open. Ctrl+K (⌘K) or / puts the cursor in it.
	//
	// With full, the Pretraga page (a phone's bottom bar): the field and,
	// under it, the guide or the suggestions, always showing. What was
	// typed comes back with Back from a page it opened.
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
		['maxi >3000', 'računi iz Maxija preko 3.000'],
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

<div class="search" class:full bind:this={box} role="search">
	<!-- With the panel showing, the field widens to it and the two read as
	     one card: the field its top, the panel the rest. -->
	<div
		class="field"
		class:merged={shown && !full}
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
				<div>
					<p class="section">Po nazivu</p>
					<p class="hint">
						Deo imena prodavca, stavke ili kategorije, npr. <button type="button" class="ex" onpointerdown={(e) => e.preventDefault()} onclick={() => example('čokolada')}><code>čokolada</code></button>. Velika slova i kvačice nisu važni: <code>c</code> nalazi i č i ć, <code>dj</code> nalazi đ.
					</p>

					<p class="section">Zajedno</p>
					<dl>
						{#each together as [code, meaning] (code)}
							<dt><button type="button" class="ex" onpointerdown={(e) => e.preventDefault()} onclick={() => example(code)}><code>{code}</code></button></dt>
							<dd>{meaning}</dd>
						{/each}
					</dl>
				</div>

				<div>
					<p class="section">Po iznosu, u {viewCurrency()}</p>
					<dl class="two">
						{#each byAmount as [code, meaning] (code)}
							<dt><button type="button" class="ex" onpointerdown={(e) => e.preventDefault()} onclick={() => example(code)}><code>{code}</code></button></dt>
							<dd>{meaning}</dd>
						{/each}
					</dl>
					<p class="hint">Iznos može i kao 3.000 ili 3.000,50. Računi u drugim valutama se porede po vrednosti u dinarima na dan računa (srednji kurs NBS).</p>
				</div>
			</div>

			{#if !full}<p class="keys"><kbd>↑</kbd><kbd>↓</kbd> biranje · <kbd>Enter</kbd> otvaranje · <kbd>Esc</kbd> zatvaranje</p>{/if}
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
							<Icon size={18} aria-hidden="true" />
							<span class="text">
								<span class="label">{s.label}</span>
								{#if s.detail}<span class="detail">{s.detail}</span>{/if}
							</span>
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
		</div>
	{/if}
</div>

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
		background: var(--surface);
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
		max-height: min(70vh, 560px);
		overflow-y: auto;
		padding: 12px;
		color: var(--text);
		box-shadow: var(--shadow);
	}

	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.section {
		padding: 10px 10px 4px;
		color: var(--muted);
		font-size: 0.75rem;
		font-weight: 650;
		text-transform: uppercase;
		letter-spacing: 0.04em;
	}

	[role='option'] {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 8px 10px;
		border-radius: var(--radius-sm);
		cursor: pointer;
	}

	[role='option'] :global(svg) {
		flex: none;
		color: var(--muted);
	}

	[role='option'].active {
		background: var(--accent-soft);
	}

	[role='option'].active :global(svg) {
		color: var(--accent);
	}

	.text {
		display: grid;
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

	.guide {
		padding: 6px 8px 10px;
	}

	.guide .hint {
		margin: 0;
		padding: 2px 10px 6px;
		color: var(--muted);
		font-size: 0.875rem;
		line-height: 1.5;
	}

	.guide dl {
		display: grid;
		grid-template-columns: max-content 1fr;
		align-items: center;
		gap: 2px 14px;
		margin: 0;
		padding: 2px 10px 6px;
		font-size: 0.875rem;
	}

	/* Side by side: by name and together on the left, by amount on the
	   right, its codes one under the other. */
	.guide .cols {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0 12px;
	}

	.guide .cols > div {
		min-width: 0;
	}

	.guide dd {
		margin: 0;
		color: var(--muted);
	}

	.ex {
		padding: 0;
		border: 0;
		background: none;
		font: inherit;
		color: inherit;
		cursor: pointer;
	}

	.guide code {
		display: inline-block;
		padding: 1px 6px;
		border-radius: 6px;
		background: var(--surface-2);
		color: var(--text);
		font-size: 0.8125rem;
	}

	.ex:hover code,
	.ex:focus-visible code {
		background: var(--accent-soft);
		color: var(--accent);
	}

	.ex:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
		border-radius: 6px;
	}

	.guide .keys {
		margin: 6px 0 0;
		padding: 8px 10px 0;
		border-top: 1px solid var(--border);
		color: var(--muted);
		font-size: 0.8125rem;
	}

	.guide .keys kbd {
		position: static;
		transform: none;
		display: inline-block;
		margin-right: 3px;
		padding: 0 5px;
		border: 1px solid var(--border);
		border-radius: 5px;
		color: var(--text);
		font: inherit;
		font-size: 0.75rem;
	}

	.note {
		margin: 0;
		padding: 12px 10px;
		color: var(--muted);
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

	@media (max-width: 720px) {
		.full .guide .cols {
			grid-template-columns: 1fr;
		}
	}
</style>
