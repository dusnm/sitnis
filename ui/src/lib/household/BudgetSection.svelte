<script lang="ts">
	import Picker from '#lib/components/Picker.svelte';
	// The household's budget, on Domaćinstvo: how much it means to spend in
	// a month from a chosen day, what's left of it, and, with "Po grupama"
	// on, its split by category group, a slider for each that takes from
	// or gives to the others, so they always add up. A group can be locked
	// to keep its share while the others move. Off, the split is a
	// greyed-out preview.
	import { ask } from '#lib/dialog.svelte.ts';
	import { del, get, put } from '#lib/api.ts';
	import BigMoney from '#lib/components/BigMoney.svelte';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import Toggle from '#lib/components/Toggle.svelte';
	import Lock from '@lucide/svelte/icons/lock';
	import LockOpen from '@lucide/svelte/icons/lock-open';
	import RotateCcw from '@lucide/svelte/icons/rotate-ccw';
	import { allot, amountText, meterLevel, percent, periodText, rebalance, type BudgetOverview } from '#lib/budget.ts';
	import { groupColorOf } from '#lib/categories.svelte.ts';
	import { count, money, parseMoney } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import { reportCurrency } from '#lib/view.svelte.ts';
	import { filterSearch, GROUP, noFilters } from '#lib/filters.ts';

	let o = $state<BudgetOverview | null>(null);
	let error = $state('');
	let busy = $state<string | null>(null);

	// The form: shown without a budget, or while changing it.
	let editing = $state(false);
	let amountInput = $state('');
	let startDay = $state(1);

	// The split as the sliders have it, in the groups' order.
	let draft = $state<number[]>([]);
	// Which groups keep their share while the others move.
	let locks = $state<boolean[]>([]);

	function show(data: BudgetOverview) {
		o = data;
		draft = data.groups.map((g) => g.share);
		locks = data.groups.map((g) => g.locked);
		amountInput = amountText(data.budget?.amount ?? data.proposed);
		startDay = data.budget?.start_day ?? 1;
	}

	$effect(() => {
		const currency = reportCurrency();
		let cancelled = false;
		get<BudgetOverview>('/budget', { query: { currency } })
			.then(({ data }) => !cancelled && show(data))
			.catch((err) => !cancelled && (error = message(err)));

		return () => (cancelled = true);
	});

	const budget = $derived(o?.budget ?? null);
	const currency = $derived(budget?.currency ?? o?.currency ?? 'RSD');
	const advanced = $derived(budget?.advanced ?? false);
	const typed = $derived(parseMoney(amountInput));
	// What the split is shown of: the budget, or the amount being typed.
	const total = $derived(editing || !budget ? (typed ?? 0) : budget.amount);
	const allotted = $derived(allot(total, draft));
	const used = $derived(budget ? Math.min(o!.spent / budget.amount, 1) : 0);
	const over = $derived(!!budget && o!.remaining < 0);
	const perDay = $derived(budget && o!.remaining > 0 && o!.days_left > 0 ? Math.floor(o!.remaining / o!.days_left) : 0);

	async function save(fields: { advanced?: boolean; shares?: boolean }, what: string) {
		const amount = budget && !editing ? budget.amount : typed;
		if (!amount || amount <= 0) {
			error = 'Unesite iznos budžeta.';
			return;
		}

		busy = what;
		error = '';
		try {
			const { data } = await put<BudgetOverview>('/budget', {
				amount,
				currency,
				start_day: editing || !budget ? startDay : budget.start_day,
				advanced: fields.advanced ?? advanced,
				shares: fields.shares && o ? o.groups.map((g, i) => ({ group_id: g.id, share: draft[i], locked: locks[i] })) : undefined
			});
			show(data);
			editing = false;
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	const submit = (e: SubmitEvent) => {
		e.preventDefault();
		// A new budget takes the split it was shown with.
		return save({ shares: !budget }, 'save');
	};

	function cancel() {
		if (o) show(o);
		editing = false;
	}

	async function remove() {
		const ok = await ask({
			title: 'Ukloniti budžet?',
			message: 'Budžet i njegova raspodela po grupama se brišu za celo domaćinstvo; troškovi ostaju.',
			confirm: 'Ukloni',
			danger: true
		});
		if (!ok) return;

		busy = 'remove';
		error = '';
		try {
			await del('/budget');
			const { data } = await get<BudgetOverview>('/budget', { query: { currency: reportCurrency() } });
			show(data);
			editing = false;
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	// The slider's own value is put back to the share it got, so it stops
	// where the locked groups leave off.
	function slide(i: number, el: HTMLInputElement) {
		draft = rebalance(draft, i, +el.value, locks);
		el.value = String(draft[i]);
	}

	function toggleLock(i: number) {
		locks[i] = !locks[i];
		save({ shares: true }, 'lock');
	}

	// Troškovi filtered to a group's receipts and items in the budget's
	// month, every member's (an empty owner is all of them).
	const spentHref = (groupID: string) =>
		'/expenses' + filterSearch({ ...noFilters(), category: GROUP + groupID, from: o!.period.from, to: o!.period.to });

	// Whether any group other than i is free to give way.
	const canGive = (i: number) => locks.some((l, j) => j !== i && !l);

	function reset() {
		if (!o) return;
		const by = new Map(o.suggested.map((s) => [s.group_id, s.share]));
		draft = o.groups.map((g) => by.get(g.id) ?? 0);
		locks = o.groups.map(() => false);
		save({ shares: true }, 'reset');
	}
</script>

<section class="card stack" id="budget" aria-labelledby="budget-title">
	<div class="spread">
		<h2 id="budget-title">Budžet</h2>
		{#if budget && !editing}
			<button class="btn small primary" onclick={() => (editing = true)}>Izmeni</button>
		{/if}
	</div>

	{#if error}<p class="alert" role="alert">{error}</p>{/if}

	{#if !o}
		{#if !error}<Skeleton variant="lines" />{/if}
	{:else}
		{#if budget && !editing}
			<p class="small muted period">
				{periodText(o.period.from, o.period.to)} · još {count(o.days_left, 'dan', 'dana', 'dana')}
			</p>
			<div class="figures">
				<div>
					<span class="small muted">Potrošeno</span>
					<div class="num big"><BigMoney amount={o.spent} {currency} /></div>
				</div>
				<div class:over>
					<span class="small muted">{over ? 'Prekoračeno' : 'Preostalo'}</span>
					<div class="num big"><BigMoney amount={Math.abs(o.remaining)} {currency} /></div>
				</div>
			</div>
			<div
				class={`budget-meter ${meterLevel(o.spent, budget.amount)}`}
				role="meter"
				aria-label="Potrošeno od budžeta"
				aria-valuemin={0}
				aria-valuemax={100}
				aria-valuenow={Math.round(used * 100)}
			>
				<span style:width={`${used * 100}%`}></span>
			</div>
			<p class="small muted">
				{[
					`Od ${money(budget.amount, currency)}`,
					perDay ? `dnevno još ${money(perDay, currency)}` : '',
					budget.start_day > 1 ? `mesec počinje ${budget.start_day}.` : ''
				]
					.filter(Boolean)
					.join(' · ')}
			</p>
		{:else}
			{#if !budget}
				<p class="small muted">
					Koliko domaćinstvo planira da potroši mesečno? Računa se sve što članovi potroše, kao u Statistici.
					{#if o.proposed}Prethodna tri meseca prosečno ste trošili {money(o.proposed, currency)}.{/if}
				</p>
			{/if}
			<form class="settings" onsubmit={submit}>
				<label class="field">
					<span>Iznos mesečno ({currency})</span>
					<input bind:value={amountInput} inputmode="decimal" autocomplete="off" placeholder="npr. 80000" required />
				</label>
				<label class="field">
					<span>Mesec počinje</span>
					<Picker
						title="Mesec počinje"
						value={String(startDay)}
						options={Array.from({ length: 28 }, (_, i) => ({ value: String(i + 1), label: `${i + 1}. u mesecu` }))}
						searchable={false}
						onchange={(v) => (startDay = Number(v))}
					/>
				</label>
				<div class="row actions">
					<button class="btn primary" disabled={busy === 'save'}>{budget ? 'Sačuvaj' : 'Postavi budžet'}</button>
					{#if editing}
						<button type="button" class="btn ghost" onclick={cancel}>Otkaži</button>
					{/if}
					{#if editing && budget}
						<button type="button" class="btn ghost danger" disabled={busy === 'remove'} onclick={remove}>Ukloni budžet</button>
					{/if}
				</div>
			</form>
		{/if}

		<div class="split">
			<div class="spread">
				<h3 id="budget-advanced">Po grupama</h3>
				<Toggle
					checked={advanced}
					labelledby="budget-advanced"
					describedby="budget-advanced-note"
					disabled={!budget}
					busy={busy === 'advanced'}
					onchange={(on) => save({ advanced: on, shares: true }, 'advanced')}
				/>
			</div>
			<p class="small muted" id="budget-advanced-note">
				{#if advanced}
					Pomerite klizač da grupi date više ili manje; ostale grupe se srazmerno prilagođavaju, pa zbir ostaje isti. Zaključajte grupu katancem da
					njen iznos ostane isti dok pomerate ostale. Nesvrstane stavke se računaju u Ostalo.
				{:else if budget}
					Uključite da budžet podelite po grupama kategorija. Do tada je raspodela ispod samo pregled.
				{:else}
					Kad postavite budžet, možete ga podeliti po grupama kategorija. Ovo je pregled, po potrošnji iz prethodna tri meseca.
				{/if}
			</p>

			{#if advanced}
				<div class="reset">
					<button class="btn small primary" disabled={!!busy} onclick={reset}>
						{#if busy === 'reset'}<span class="spinner"></span>{:else}<RotateCcw size={16} aria-hidden="true" />{/if}
						Podrazumevana raspodela
					</button>
				</div>
			{/if}

			<ul class="groups" class:preview={!advanced}>
				{#each o.groups as g, i (g.id)}
					{@const left = allotted[i] - g.spent}
					{@const stuck = locks[i] || !canGive(i)}
					<li style:--c={groupColorOf(g.id)} class:locked={locks[i]} class:overdrawn={advanced && left < 0}>
						<div class="line">
							<a
								class="name"
								id={`budget-group-${g.id}`}
								href={spentHref(g.id)}
								title={`Računi i stavke grupe ${g.name} za ${periodText(o.period.from, o.period.to)}, svih članova`}
								><span class="dot" aria-hidden="true"></span>{g.name}</a
							>
							<span class="num">{money(allotted[i], currency)} <span class="small muted">{percent(draft[i])}</span></span>
						</div>
						<div class="track">
							<input
								type="range"
								min="0"
								max="10000"
								step="10"
								value={draft[i]}
								style:--f={draft[i] / 10000}
								disabled={!advanced || !!busy || stuck}
								aria-labelledby={`budget-group-${g.id}`}
								aria-valuetext={`${percent(draft[i])}, ${money(allotted[i], currency)}`}
								oninput={(e) => slide(i, e.currentTarget)}
								onchange={() => save({ shares: true }, 'shares')}
							/>
							{#if budget}
								<button
									type="button"
									class="lock"
									aria-pressed={locks[i]}
									aria-label={`${locks[i] ? 'Otključaj' : 'Zaključaj'} ${g.name}`}
									title={locks[i] ? 'Zaključano: iznos ostaje isti. Kliknite da otključate.' : 'Zaključajte da iznos ostane isti'}
									disabled={!advanced || !!busy}
									onclick={() => toggleLock(i)}
								>
									{#if locks[i]}<Lock size={15} />{:else}<LockOpen size={15} />{/if}
								</button>
							{/if}
						</div>
						{#if budget}
							<span class="small spent">
								Potrošeno {money(g.spent, currency)}{#if advanced && (allotted[i] > 0 || left < 0)}{' · '}{left < 0
										? `${money(-left, currency)} preko`
										: `ostaje ${money(left, currency)}`}{/if}
							</span>
						{/if}
					</li>
				{/each}
			</ul>
		</div>
	{/if}
</section>

<style>
	h2,
	h3 {
		margin: 0;
	}

	h3 {
		font-size: 1rem;
	}

	.period {
		margin: 0;
	}

	.figures {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: var(--space);
	}

	.big {
		font-size: clamp(1.2rem, 5vw, 1.75rem);
		font-weight: 700;
	}

	.over,
	.over .small {
		color: var(--budget-over);
	}


	.settings {
		display: grid;
		gap: 12px;
		grid-template-columns: 1fr 1fr;
	}

	.settings .actions {
		grid-column: 1 / -1;
	}

	@media (max-width: 520px) {
		.settings {
			grid-template-columns: 1fr;
		}
	}

	.split {
		display: grid;
		gap: 10px;
		padding-top: var(--space);
		border-top: 1px solid var(--border);
	}

	.split p {
		margin: 0;
	}

	/* The way back to the suggested split, set apart above the groups. */
	.reset {
		margin: 8px 0 10px;
	}

	.groups {
		display: grid;
		gap: 16px;
		margin: 6px 0 0;
		padding: 0;
		list-style: none;
	}

	/* Each group on a tile tinted in its colour, so the rows don't run
	   together; an overdrawn group's in the overdrawn colour. */
	.groups li {
		--tint: var(--c, var(--accent));
		display: grid;
		gap: 4px;
		padding: 10px 12px 8px;
		border: 1px solid color-mix(in srgb, var(--tint) 22%, transparent);
		border-radius: var(--radius-sm);
		background: color-mix(in srgb, var(--tint) 7%, transparent);
	}

	.groups li.overdrawn {
		--tint: var(--budget-over);
	}

	/* On phones the tiles and their amounts a little tighter, so the
	   groups' names keep to one line. */
	@media (max-width: 480px) {
		.groups li {
			padding: 8px 10px 6px;
		}

		.line .num {
			font-size: 0.875rem;
		}

		.line .num .small {
			font-size: 0.75rem;
		}
	}

	.line {
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		gap: 12px;
	}

	.name {
		min-width: 0;
		overflow-wrap: anywhere;
	}

	.line .num {
		white-space: nowrap;
	}

	/* The slider with its lock at the end: --[ ‹ › ]-- 🔒 */
	.track {
		display: flex;
		align-items: center;
		gap: 6px;
	}

	.track input {
		flex: 1;
		min-width: 0;
	}

	.lock {
		display: inline-grid;
		place-items: center;
		align-self: center;
		width: 30px;
		height: 30px;
		flex: none;
		margin-right: -6px;
		padding: 0;
		border: 0;
		border-radius: 50%;
		background: none;
		color: var(--muted);
		cursor: pointer;
	}

	.lock:hover:not(:disabled) {
		background: var(--surface-2);
		color: var(--text);
	}

	.lock[aria-pressed='true'] {
		color: var(--c, var(--accent));
	}

	/* A locked group's slider stays where it is. */
	.locked input[type='range'],
	input[type='range']:disabled {
		cursor: default;
	}

	.groups:not(.preview) input[type='range']:disabled {
		opacity: 0.55;
	}

	/* A group's slider: a thin track filled in the group's colour up to a
	   pill-shaped grip with ‹ › on it, --[ ‹ › ]--. The fill ends at the
	   grip's centre, which travels between half a grip from either end. */
	input[type='range'] {
		--grip: 32px;
		/* The track's unfilled part, visible on any group's tint. */
		--rail: color-mix(in srgb, var(--text) 16%, transparent);
		--grip-h: 18px;
		--track: 4px;
		--arrows: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 18'%3E%3Cpath d='M13 5.5l-3.5 3.5 3.5 3.5M19 5.5l3.5 3.5-3.5 3.5' fill='none' stroke='%230e1712' stroke-width='1.8' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
		/* The fill up to the grip, then a dotted rail the rest of the way. */
		--fill:
			linear-gradient(
				to right,
				var(--fill-c, var(--c, var(--accent))) calc(var(--grip) / 2 + (100% - var(--grip)) * var(--f, 0)),
				transparent 0
			),
			repeating-linear-gradient(to right, var(--rail) 0 4px, transparent 4px 8px);
		appearance: none;
		width: 100%;
		height: 28px;
		margin: 0;
		padding: 0;
		border: 0;
		background: none;
		cursor: grab;
	}

	input[type='range']:active {
		cursor: grabbing;
	}

	input[type='range']::-webkit-slider-runnable-track {
		height: var(--track);
		border-radius: 2px;
		background: var(--fill);
	}

	input[type='range']::-moz-range-track {
		height: var(--track);
		border-radius: 2px;
		background: var(--fill);
	}

	input[type='range']::-webkit-slider-thumb {
		appearance: none;
		width: var(--grip);
		height: var(--grip-h);
		margin-top: calc((var(--track) - var(--grip-h)) / 2);
		border: 0;
		border-radius: calc(var(--grip-h) / 2);
		background: var(--arrows) center / 100% 100% no-repeat, var(--c, var(--accent));
		box-shadow: 0 1px 3px rgb(0 0 0 / 0.35);
		transition: transform 0.12s ease;
	}

	input[type='range']::-moz-range-thumb {
		width: var(--grip);
		height: var(--grip-h);
		border: 0;
		border-radius: calc(var(--grip-h) / 2);
		background: var(--arrows) center / 100% 100% no-repeat, var(--c, var(--accent));
		box-shadow: 0 1px 3px rgb(0 0 0 / 0.35);
		transition: transform 0.12s ease;
	}

	input[type='range']:active::-webkit-slider-thumb {
		transform: scale(1.08);
	}

	input[type='range']:active::-moz-range-thumb {
		transform: scale(1.08);
	}

	input[type='range']:focus-visible {
		outline: none;
	}

	input[type='range']:focus-visible::-webkit-slider-thumb {
		outline: 2px solid var(--text);
		outline-offset: 2px;
	}

	input[type='range']:focus-visible::-moz-range-thumb {
		outline: 2px solid var(--text);
		outline-offset: 2px;
	}

	/* What a group spent, and with the split on what's left of its part;
	   in the overdrawn colour once it's past it, as is its slider's fill. */
	.spent {
		color: var(--muted);
	}

	.overdrawn .spent {
		color: var(--budget-over);
	}


	.overdrawn input[type='range'] {
		--fill-c: var(--budget-over);
	}

	/* The group's name links to its receipts in Troškovi. */
	a.name {
		color: inherit;
		text-decoration: none;
	}

	a.name:hover {
		color: var(--tint, var(--accent));
	}

	.dot {
		display: inline-block;
		width: 10px;
		height: 10px;
		margin-right: 8px;
		border-radius: 50%;
		background: var(--c);
	}

	/* Off, the split is a preview: greyed out, nothing to drag. */
	.preview {
		opacity: 0.5;
		filter: grayscale(1);
	}

	.preview input[type='range'] {
		pointer-events: none;
	}
</style>
