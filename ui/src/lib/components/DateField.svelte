<script lang="ts">
	// A date in the Serbian format ("2. 12. 2026."), typed or picked from a
	// Monday-first calendar. The value is ISO ("2026-12-02", or "" when
	// empty), like <input type="date">'s, whose display follows the
	// browser's locale instead. One-way: pass value and take changes from
	// onchange.
	import { untrack } from 'svelte';
	import { calendarNames, DATE_PLACEHOLDER, dateText, parseDateText } from '#lib/format.ts';

	let {
		value = '',
		label,
		required = false,
		min = '',
		max = '',
		onchange
	}: {
		value?: string;
		label: string;
		required?: boolean;
		min?: string;
		max?: string;
		onchange: (value: string) => void;
	} = $props();

	let text = $state(dateText(untrack(() => value)));
	let invalid = $state(false);
	let open = $state(false);
	let input = $state<HTMLInputElement>();
	let root = $state<HTMLElement>();

	// Follow outside changes (e.g. the URL), not our own typing.
	$effect(() => {
		const v = value;
		untrack(() => {
			if (parseDateText(text) !== v && !(v === '' && text.trim() === '')) text = dateText(v);
		});
	});

	const outOfRange = (iso: string) => (min !== '' && iso < min) || (max !== '' && iso > max);

	function set(iso: string) {
		text = dateText(iso);
		invalid = false;
		input?.setCustomValidity('');
		if (iso !== value) onchange(iso);
	}

	function commit() {
		if (text.trim() === '') {
			invalid = false;
			input?.setCustomValidity('');
			if (value !== '') onchange('');
			return;
		}

		const iso = parseDateText(text);
		if (!iso || outOfRange(iso)) {
			invalid = true;
			input?.setCustomValidity(iso ? 'Datum je van dozvoljenog opsega.' : `Unesite datum kao ${dateText('2026-12-02')}`);
			return;
		}

		set(iso);
	}

	// The calendar's month, and its days from Monday.
	let shown = $state({ year: 2026, month: 0 });

	function openCalendar() {
		const base = parseDateText(text) ?? value ?? '';
		const d = base ? new Date(`${base}T00:00:00Z`) : new Date();
		shown = { year: d.getUTCFullYear(), month: d.getUTCMonth() };
		open = true;
	}

	function move(months: number) {
		const d = new Date(Date.UTC(shown.year, shown.month + months, 1));
		shown = { year: d.getUTCFullYear(), month: d.getUTCMonth() };
	}

	const iso = (y: number, m: number, d: number) => new Date(Date.UTC(y, m, d)).toISOString().slice(0, 10);
	const today = iso(new Date().getFullYear(), new Date().getMonth(), new Date().getDate());

	const days = $derived.by(() => {
		const first = new Date(Date.UTC(shown.year, shown.month, 1));
		const lead = (first.getUTCDay() + 6) % 7; // Monday first
		const count = new Date(Date.UTC(shown.year, shown.month + 1, 0)).getUTCDate();
		const cells: (string | null)[] = Array(lead).fill(null);
		for (let d = 1; d <= count; d++) cells.push(iso(shown.year, shown.month, d));
		return cells;
	});

	function pick(day: string) {
		set(day);
		open = false;
		input?.focus();
	}

	function onWindowClick(e: MouseEvent) {
		if (open && root && !root.contains(e.target as Node)) open = false;
	}
</script>

<svelte:window onclick={onWindowClick} />

<span class="date-field" bind:this={root}>
	<input
		bind:this={input}
		bind:value={text}
		type="text"
		inputmode="numeric"
		autocomplete="off"
		placeholder={DATE_PLACEHOLDER}
		aria-label={label}
		aria-invalid={invalid}
		{required}
		onblur={commit}
		onkeydown={(e) => {
			if (e.key === 'Enter') commit();
			if (e.key === 'Escape') open = false;
		}}
		oninput={() => (invalid = false)}
	/>
	<button
		type="button"
		class="open"
		aria-label={`${label}: izaberi u kalendaru`}
		aria-expanded={open}
		onclick={() => (open ? (open = false) : openCalendar())}
	>
		<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
			<rect x="3.5" y="5" width="17" height="15" rx="2" />
			<path d="M3.5 10h17 M8 3v4 M16 3v4" />
		</svg>
	</button>

	{#if open}
		<div
			class="calendar card"
			role="dialog"
			aria-label={`${label}: kalendar`}
			tabindex="-1"
			onkeydown={(e) => e.key === 'Escape' && ((open = false), input?.focus())}
		>
			<div class="head">
				<button type="button" class="nav" aria-label="Prethodni mesec" onclick={() => move(-1)}>‹</button>
				<span class="title">{calendarNames.month(shown.year, shown.month)}</span>
				<button type="button" class="nav" aria-label="Sledeći mesec" onclick={() => move(1)}>›</button>
			</div>
			<div class="grid" role="grid">
				{#each calendarNames.weekdays as wd, i (i)}
					<span class="wd" role="columnheader" title={calendarNames.weekdaysLong[i]}>{wd}</span>
				{/each}
				{#each days as day, i (i)}
					{#if day}
						<button
							type="button"
							class="day"
							class:selected={day === value}
							class:today={day === today}
							disabled={outOfRange(day)}
							aria-label={dateText(day)}
							aria-current={day === today ? 'date' : undefined}
							onclick={() => pick(day)}>{+day.slice(8)}</button
						>
					{:else}
						<span></span>
					{/if}
				{/each}
			</div>
		</div>
	{/if}
</span>

<style>
	.date-field {
		position: relative;
		display: flex;
		align-items: stretch;
		min-width: 0;
	}

	input {
		flex: 1;
		min-width: 0;
		padding-right: 40px;
	}

	input[aria-invalid='true'] {
		border-color: var(--danger);
	}

	.open {
		position: absolute;
		right: 4px;
		top: 50%;
		transform: translateY(-50%);
		display: grid;
		place-items: center;
		width: 32px;
		height: 32px;
		border: 0;
		border-radius: var(--radius-sm);
		background: transparent;
		color: var(--muted);
		cursor: pointer;
	}

	.open:hover {
		color: var(--accent);
		background: var(--surface-2);
	}

	.open svg {
		fill: none;
		stroke: currentColor;
		stroke-width: 1.8;
		stroke-linecap: round;
	}

	.calendar {
		position: absolute;
		top: calc(100% + 6px);
		left: 0;
		z-index: 20;
		width: 280px;
		padding: 10px;
		box-shadow: 0 8px 24px rgb(0 0 0 / 25%);
	}

	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		margin-bottom: 6px;
	}

	.title {
		font-weight: 600;
	}

	.nav {
		width: 32px;
		height: 32px;
		border: 0;
		border-radius: var(--radius-sm);
		background: transparent;
		color: var(--text);
		font-size: 1.2rem;
		cursor: pointer;
	}

	.nav:hover {
		background: var(--surface-2);
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(7, 1fr);
		gap: 2px;
		text-align: center;
	}

	.wd {
		padding: 4px 0;
		color: var(--muted);
		font-size: 0.75rem;
		font-weight: 600;
	}

	.day {
		aspect-ratio: 1;
		border: 0;
		border-radius: 50%;
		background: transparent;
		color: var(--text);
		font: inherit;
		font-size: 0.875rem;
		cursor: pointer;
	}

	.day:hover:not(:disabled) {
		background: var(--surface-2);
	}

	.day.today {
		box-shadow: inset 0 0 0 1px var(--accent);
	}

	.day.selected {
		background: var(--accent);
		color: var(--on-accent);
	}

	.day:disabled {
		color: var(--muted);
		opacity: 0.4;
		cursor: default;
	}
</style>
