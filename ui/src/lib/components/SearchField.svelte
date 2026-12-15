<script lang="ts">
	// The search field in the top bar on a computer: suggestions as you
	// type (merchants, item names, categories), arrow keys to pick, Enter
	// to open. Ctrl+K (⌘K) or / puts the cursor in it.
	import FolderTree from '@lucide/svelte/icons/folders';
	import Package from '@lucide/svelte/icons/package';
	import Receipt from '@lucide/svelte/icons/receipt';
	import Search from '@lucide/svelte/icons/search';
	import Store from '@lucide/svelte/icons/store';
	import Tag from '@lucide/svelte/icons/tag';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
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
		merchant: Store,
		item: Package,
		expense: Receipt,
		category: Tag,
		group: FolderTree
	};

	// A Mac says ⌘K, everything else Ctrl K.
	const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);

	let q = $state('');
	let results = $state<SearchResults | null>(null);
	// What results are for, so an older answer can't replace a newer one.
	let resultsFor = $state('');
	let loading = $state(false);
	// The server couldn't read the amount (>3000 <1000, =3000 ~2000, …).
	let unreadable = $state(false);
	let failed = $state(false);
	let open = $state(false);
	let activeIndex = $state(0);
	let input = $state<HTMLInputElement>();
	let box = $state<HTMLElement>();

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

	// A page opening closes the list and clears the field.
	$effect(() => {
		page.url.href;
		close(true);
	});

	function close(clear = false) {
		open = false;
		activeIndex = 0;
		if (clear) q = '';
	}

	function choose(href: string) {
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
			if (open && q) {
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
		if (!input || !opensSearch(e, typing)) return;
		// Not when it's hidden (a phone's top bar has no room for it).
		if (!input.offsetParent) return;
		e.preventDefault();
		input.focus();
		input.select();
	}

	function outside(e: PointerEvent) {
		if (open && box && !box.contains(e.target as Node)) open = false;
	}
</script>

<svelte:window onkeydown={shortcut} />
<svelte:document onpointerdown={outside} />

<div class="search" bind:this={box} role="search">
	<Search class="glass" size={18} aria-hidden="true" />
	<input
		bind:this={input}
		bind:value={q}
		type="search"
		placeholder="Pretražite prodavce, stavke, iznose…"
		aria-label="Pretraga"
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
	{#if !q}
		<kbd aria-hidden="true">{mac ? '⌘K' : 'Ctrl K'}</kbd>
	{/if}

	{#if open && searchable(q)}
		<div class="panel card">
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
		margin: 0 auto;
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

	.panel {
		position: absolute;
		top: calc(100% + 8px);
		left: 0;
		right: 0;
		z-index: 20;
		max-height: min(70vh, 560px);
		overflow-y: auto;
		padding: 6px;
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

	.note {
		margin: 0;
		padding: 12px 10px;
		color: var(--muted);
	}
</style>
