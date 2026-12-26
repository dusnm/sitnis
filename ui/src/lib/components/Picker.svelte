<script lang="ts">
	// The app's dropdown, in place of <select>: the same in every browser.
	//
	// On a computer the list opens under the control, in the top layer (so
	// no card or dialog cuts it off), with a search box when there are
	// many choices: typing filters it, the letters it matched marked, the
	// arrows, Home, End and the page keys move, Enter picks and Esc
	// closes. On a phone (a narrow or a touch screen) it opens as a sheet
	// from the bottom: big rows, the search at the bottom within the
	// thumb's reach and kept above the keyboard.
	//
	// For screen readers it is a select-only combobox with a listbox, as in
	// the WAI-ARIA practices. Inside a <label class="field"> the label names
	// it and opens it, as it would a select.
	import Check from '@lucide/svelte/icons/check';
	import Search from '@lucide/svelte/icons/search';
	import X from '@lucide/svelte/icons/x';
	import { tick, type Snippet } from 'svelte';
	import { matches, parts, step, typeahead, type Match, type PickOption } from '#lib/picker.ts';

	let {
		value = $bindable(''),
		options,
		onchange,
		label,
		labelledby,
		title,
		subtitle,
		placeholder = 'Izaberite',
		disabled = false,
		required = false,
		searchable = options.length > 8,
		class: cls = '',
		trigger
	}: {
		value?: string;
		options: PickOption[];
		/** Called with the value picked, when it differs. */
		onchange?: (value: string) => void;
		/** Its name, where no <label> around it or labelledby names it. */
		label?: string;
		labelledby?: string;
		/** The phone sheet's heading; the label by default. */
		title?: string;
		/** A line under the sheet's heading, e.g. what it is for. */
		subtitle?: string;
		/** Shown when the value is none of the choices. */
		placeholder?: string;
		disabled?: boolean;
		required?: boolean;
		/** A search box over the list; by default with more than 8 choices. */
		searchable?: boolean;
		/** Classes for the control. */
		class?: string;
		/** The control's content in place of the chosen label. */
		trigger?: Snippet<[PickOption | undefined]>;
	} = $props();

	const uid = $props.id();
	const current = $derived(options.find((o) => o.value === value));

	let open = $state(false);
	let sheet = $state(false);
	let query = $state('');
	let active = $state(-1);
	let button = $state<HTMLButtonElement>();
	let panel = $state<HTMLElement>();
	let listbox = $state<HTMLElement>();
	let search = $state<HTMLInputElement>();
	// Where the panel goes, worked out on opening and on scrolling.
	let place = $state({ top: 0, left: 0, width: 0, maxHeight: 360, up: false });
	// How far the phone's keyboard covers the sheet.
	let keyboard = $state(0);

	const list: Match[] = $derived(searchable ? matches(options, query) : matches(options, ''));
	const optionID = (i: number) => `${uid}-o-${i}`;
	const sheetTitle = $derived(title ?? label ?? document.getElementById(labelledby ?? '')?.textContent ?? 'Izaberite');

	function show(typed = '') {
		if (disabled || open) return;
		sheet = matchMedia('(max-width: 720px), (pointer: coarse)').matches;
		query = searchable ? typed : '';
		const at = list.findIndex((m) => m.option.value === value);
		active = at >= 0 && !list[at]!.option.disabled ? at : step(list, -1, 'first');
		if (!searchable && typed) active = typeahead(list, active, typed);
		open = true;
	}

	function hide(refocus = true) {
		if (!open) return;
		open = false;
		keyboard = 0;
		// After the sheet has gone: while it's open the page behind is inert.
		if (refocus) tick().then(() => button?.focus({ preventScroll: true }));
	}

	function pick(option: PickOption) {
		if (option.disabled) return;
		hide();
		if (option.value === value) return;
		value = option.value;
		onchange?.(option.value);
	}

	// The panel's place under the control, or over it where there's more
	// room above.
	function position() {
		if (!button) return;
		const r = button.getBoundingClientRect();
		const below = innerHeight - r.bottom - 12;
		const above = r.top - 12;
		const up = below < 240 && above > below;
		place = {
			top: up ? r.top - 4 : r.bottom + 4,
			left: Math.max(8, Math.min(r.left, innerWidth - Math.max(r.width, 220) - 8)),
			width: r.width,
			maxHeight: Math.min(360, Math.max(160, up ? above : below)),
			up
		};
	}

	// The panel in the top layer, placed and kept in place; a press
	// anywhere else closes it.
	function popover(node: HTMLElement) {
		position();
		node.showPopover();
		const away = (e: PointerEvent) => {
			const t = e.target as Node;
			if (!node.contains(t) && !button?.contains(t)) hide(false);
		};
		addEventListener('scroll', position, true);
		addEventListener('resize', position);
		document.addEventListener('pointerdown', away, true);
		return () => {
			removeEventListener('scroll', position, true);
			removeEventListener('resize', position);
			document.removeEventListener('pointerdown', away, true);
		};
	}

	// The phone's sheet: a modal dialog, kept above the keyboard.
	function modal(node: HTMLDialogElement) {
		node.showModal();
		const vv = visualViewport;
		const fit = () => (keyboard = vv ? Math.max(0, innerHeight - vv.height - vv.offsetTop) : 0);
		vv?.addEventListener('resize', fit);
		vv?.addEventListener('scroll', fit);
		return () => {
			vv?.removeEventListener('resize', fit);
			vv?.removeEventListener('scroll', fit);
			if (node.open) node.close();
		};
	}

	// On opening: the search box or the list takes the keys, the chosen
	// one in view. On a phone nothing is focused, so the keyboard waits
	// until the search box is tapped.
	$effect(() => {
		if (!open) return;
		tick().then(() => {
			if (!sheet) (search ?? listbox)?.focus({ preventScroll: true });
			reveal(sheet ? 'center' : 'nearest');
		});
	});

	function reveal(block: ScrollLogicalPosition = 'nearest') {
		if (active < 0) return;
		document.getElementById(optionID(active))?.scrollIntoView({ block });
	}

	function moveTo(i: number) {
		active = i;
		tick().then(() => reveal());
	}

	// Typing on the closed control opens it: into the search box, or to
	// the choice that starts with the letters.
	let typed = '';
	let typedAt = 0;
	function letters(key: string) {
		typed = performance.now() - typedAt > 700 ? key : typed + key;
		typedAt = performance.now();
		return typed;
	}

	const printable = (e: KeyboardEvent) => e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey && e.key !== ' ';

	function onTriggerKey(e: KeyboardEvent) {
		if (open) return;
		if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key) || (e.altKey && e.key === 'ArrowDown')) {
			e.preventDefault();
			show();
		} else if (printable(e)) {
			e.preventDefault();
			show(searchable ? e.key : letters(e.key));
		}
	}

	function onListKey(e: KeyboardEvent) {
		const page = Math.max(1, Math.floor(place.maxHeight / 36) - 1);
		const moves: Record<string, number | 'first' | 'last'> = { ArrowDown: 1, ArrowUp: -1, PageDown: page, PageUp: -page };
		if (e.key in moves) {
			e.preventDefault();
			moveTo(step(list, active, moves[e.key]!));
		} else if ((e.key === 'Home' || e.key === 'End') && (!searchable || e.ctrlKey)) {
			e.preventDefault();
			moveTo(step(list, active, e.key === 'Home' ? 'first' : 'last'));
		} else if (e.key === 'Enter') {
			// Not the form's submit, when it's in one.
			e.preventDefault();
			const m = list[active];
			if (m) pick(m.option);
		} else if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			hide();
		} else if (e.key === 'Tab') {
			hide(false);
		} else if (!searchable && printable(e)) {
			moveTo(typeahead(list, active, letters(e.key)));
		}
	}

	function onSearch() {
		active = step(list, -1, 'first');
		tick().then(() => reveal());
	}
</script>

<button
	bind:this={button}
	type="button"
	class="select pk {cls}"
	class:empty={!current}
	role="combobox"
	aria-haspopup="listbox"
	aria-expanded={open}
	aria-controls={open ? `${uid}-list` : undefined}
	aria-label={label}
	aria-labelledby={labelledby}
	aria-required={required || undefined}
	{disabled}
	onclick={() => (open ? hide() : show())}
	onkeydown={onTriggerKey}
>
	{#if trigger}{@render trigger(current)}{:else}<span class="pk-text">{current?.label ?? placeholder}</span>{/if}
</button>
{#if required}
	<!-- Lets the form's own check ask for a choice, as a required select's does. -->
	<input class="pk-proxy" tabindex="-1" aria-hidden="true" value={value} required oninvalid={() => button?.focus()} />
{/if}

{#snippet options_(big: boolean)}
	<div
		bind:this={listbox}
		id={`${uid}-list`}
		class="pk-list"
		class:big
		role="listbox"
		tabindex="-1"
		aria-label={sheetTitle}
		aria-activedescendant={!searchable && active >= 0 ? optionID(active) : undefined}
		onkeydown={searchable ? undefined : onListKey}
	>
		{#each list as m, i (m.option.value)}
			{#if m.option.group && m.option.group !== list[i - 1]?.option.group}
				<div class="pk-group" role="presentation">{m.option.group}</div>
			{/if}
			<!-- The keys are the list's or the search box's (aria-activedescendant), as the ARIA practices have it. -->
			<!-- svelte-ignore a11y_interactive_supports_focus, a11y_click_events_have_key_events -->
			<div
				id={optionID(i)}
				class="pk-option"
				class:active={i === active && !big}
				class:chosen={m.option.value === value}
				class:off={m.option.disabled}
				role="option"
				aria-selected={m.option.value === value}
				aria-disabled={m.option.disabled || undefined}
				onpointermove={() => !big && !m.option.disabled && (active = i)}
				onclick={(e) => {
					e.preventDefault();
					pick(m.option);
				}}
			>
				{#if m.option.color}<span class="pk-dot" style:background={m.option.color} aria-hidden="true"></span>{/if}
				<span class="pk-label"
					>{#each parts(m.option.label, m.marks) as p, k (k)}{#if p.mark}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}</span
				>
				{#if m.option.value === value}<Check class="pk-check" size={big ? 18 : 16} aria-hidden="true" />{/if}
			</div>
		{:else}
			<div class="pk-none" role="presentation">Nema izbora za „{query}“.</div>
		{/each}
	</div>
{/snippet}

{#snippet searchBox()}
	<div class="pk-search">
		<Search size={16} aria-hidden="true" />
		<input
			bind:this={search}
			bind:value={query}
			type="search"
			role="combobox"
			aria-expanded="true"
			aria-controls={`${uid}-list`}
			aria-autocomplete="list"
			aria-activedescendant={!sheet && active >= 0 ? optionID(active) : undefined}
			aria-label={`Pretraži: ${sheetTitle}`}
			placeholder="Pretražite"
			autocomplete="off"
			enterkeyhint="done"
			oninput={onSearch}
			onkeydown={onListKey}
		/>
	</div>
{/snippet}

{#if open && !sheet}
	<!-- In a <label>, a click in here would go on to the control: preventDefault stops it. -->
	<div
		bind:this={panel}
		{@attach popover}
		popover="manual"
		class="pk-panel"
		class:up={place.up}
		style:top={place.up ? 'auto' : `${place.top}px`}
		style:bottom={place.up ? `${innerHeight - place.top}px` : 'auto'}
		style:left={`${place.left}px`}
		style:min-width={`${Math.max(place.width, 220)}px`}
		style:max-height={`${place.maxHeight}px`}
		onclick={(e) => e.preventDefault()}
		onfocusout={(e) => {
			if (!panel?.contains(e.relatedTarget as Node) && e.relatedTarget !== button) hide(false);
		}}
		role="presentation"
	>
		{#if searchable}{@render searchBox()}{/if}
		{@render options_(false)}
	</div>
{:else if open}
	<dialog
		{@attach modal}
		class="pk-sheet"
		style:--kb={`${keyboard}px`}
		aria-labelledby={`${uid}-title`}
		oncancel={(e) => {
			e.preventDefault();
			hide();
		}}
		onclick={(e) => {
			e.preventDefault();
			if (e.target === e.currentTarget) hide();
		}}
	>
		<div class="pk-sheet-body">
			<header>
				<div>
					<h2 id={`${uid}-title`}>{sheetTitle}</h2>
					{#if subtitle}<p class="small muted">{subtitle}</p>{/if}
				</div>
				<button type="button" class="pk-close" aria-label="Zatvori" onclick={() => hide()}><X size={20} /></button>
			</header>
			{@render options_(true)}
			{#if searchable}{@render searchBox()}{/if}
		</div>
	</dialog>
{/if}

<style>
	.pk {
		display: flex;
		align-items: center;
		gap: 8px;
		text-align: left;
	}

	.pk-text {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.empty .pk-text {
		color: var(--muted);
	}

	.pk-proxy {
		position: absolute;
		width: 1px;
		height: 1px;
		min-height: 0;
		padding: 0;
		border: 0;
		opacity: 0;
		pointer-events: none;
	}

	/* The list under the control, in the top layer. */
	.pk-panel {
		position: fixed;
		inset: auto;
		max-width: min(380px, calc(100vw - 16px));
		margin: 0;
		padding: 4px;
		display: flex;
		flex-direction: column;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--surface);
		color: var(--text);
		box-shadow:
			0 12px 32px rgb(0 0 0 / 18%),
			0 2px 6px rgb(0 0 0 / 8%);
		font-size: 0.95rem;
		font-weight: 400;
	}

	.pk-panel.up {
		flex-direction: column-reverse;
	}

	.pk-list {
		flex: 0 1 auto;
		min-height: 0;
		overflow-y: auto;
		overscroll-behavior: contain;
		outline: none;
	}

	.pk-group {
		padding: 10px 12px 4px;
		font-size: 0.75rem;
		font-weight: 600;
		letter-spacing: 0.02em;
		color: var(--muted);
	}

	.pk-option {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 8px 12px;
		border-radius: 6px;
		cursor: pointer;
		line-height: 1.3;
	}

	.pk-option.active {
		background: var(--surface-2);
	}

	.pk-option.chosen {
		color: var(--accent);
		font-weight: 600;
	}

	.pk-option.off {
		color: var(--muted);
		cursor: default;
	}

	.pk-dot {
		flex: none;
		width: 9px;
		height: 9px;
		border-radius: 50%;
	}

	.pk-label {
		flex: 1;
		min-width: 0;
	}

	.pk-label mark {
		background: color-mix(in srgb, var(--accent) 22%, transparent);
		color: inherit;
		border-radius: 3px;
	}

	.pk-option :global(.pk-check) {
		flex: none;
		margin-left: auto;
		color: var(--accent);
	}

	.pk-none {
		padding: 12px;
		color: var(--muted);
		font-size: 0.9rem;
	}

	.pk-search {
		flex: none;
		display: flex;
		align-items: center;
		gap: 8px;
		margin: 2px 2px 6px;
		padding: 0 10px;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface-2);
		color: var(--muted);
	}

	.pk-panel.up .pk-search {
		margin: 6px 2px 2px;
	}

	.pk-search:focus-within {
		border-color: var(--accent);
	}

	.pk-search input {
		min-height: 34px;
		padding: 6px 0;
		border: 0;
		background: none;
		outline: none;
		color: var(--text);
	}

	/* The phone's sheet, from the bottom. */
	.pk-sheet {
		width: 100vw;
		max-width: none;
		max-height: calc(100dvh - 48px - var(--kb, 0px));
		margin: auto 0 var(--kb, 0px);
		padding: 0;
		border: 1px solid var(--border);
		border-width: 1px 0 0;
		border-radius: var(--radius) var(--radius) 0 0;
		background: var(--surface);
		color: var(--text);
		box-shadow: 0 -12px 40px rgb(0 0 0 / 25%);
		/* Only the phone's sheet moves: it comes from the bottom edge. */
		animation: slide 0.16s cubic-bezier(0.2, 0.8, 0.3, 1);
	}

	.pk-sheet::backdrop {
		background: rgb(0 0 0 / 45%);
		animation: fade 0.16s ease-out;
	}

	.pk-sheet-body {
		display: flex;
		flex-direction: column;
		max-height: inherit;
		padding: 18px 16px calc(14px + env(safe-area-inset-bottom));
	}

	.pk-sheet header {
		flex: none;
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 12px;
		padding: 0 4px 12px;
	}

	.pk-sheet h2 {
		margin: 0;
		font-size: 1.1rem;
	}

	.pk-sheet header p {
		margin: 4px 0 0;
	}

	.pk-close {
		flex: none;
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		margin: -6px -6px 0 0;
		border: 0;
		border-radius: 50%;
		background: var(--surface-2);
		color: var(--muted);
	}

	.pk-list.big .pk-option {
		min-height: 48px;
		padding: 10px 8px;
		border-radius: 0;
		border-bottom: 1px solid var(--border);
		font-size: 1rem;
	}

	.pk-list.big .pk-group {
		padding: 16px 8px 6px;
	}

	.pk-list.big .pk-option:active {
		background: var(--surface-2);
	}

	.pk-sheet .pk-search {
		margin: 12px 0 0;
		padding: 0 12px;
		border-radius: 999px;
	}

	.pk-sheet .pk-search input {
		min-height: 44px;
		/* 16px keeps iOS from zooming in on it. */
		font-size: 1rem;
	}

	@keyframes slide {
		from {
			transform: translateY(100%);
		}
	}

	@keyframes fade {
		from {
			opacity: 0;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.pk-sheet,
		.pk-sheet::backdrop {
			animation: none;
		}
	}
</style>
