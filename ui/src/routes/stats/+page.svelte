<script lang="ts">
	import ChartColumn from '@lucide/svelte/icons/chart-column';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { colorOf, groupColorOf } from '#lib/categories.svelte.ts';
	import BigMoney from '#lib/components/BigMoney.svelte';
	import { reportCurrency } from '#lib/view.svelte.ts';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get } from '#lib/api.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import BarChart from '#lib/components/BarChart.svelte';
	import DateField from '#lib/components/DateField.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import { count, date, money } from '#lib/format.ts';
	import { memberName } from '#lib/members.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import { apiQuery, BASES, change, choiceSearch, FEES_LABEL, PRESETS, readChoice, type Choice } from '#lib/stats.ts';
	import type { Stats } from '#lib/types.ts';

	const choice = $derived(readChoice(page.url.searchParams));

	let stats = $state<Stats | null>(null);
	let loading = $state(false);
	let error = $state('');

	// Custom range inputs, copied from the URL.
	let from = $state('');
	let to = $state('');
	$effect(() => {
		from = choice.from;
		to = choice.to;
	});

	$effect(() => {
		const q = apiQuery(choice);
		if (!q) {
			stats = null;
			return;
		}

		let cancelled = false;
		loading = true;
		error = '';
		get<Stats>('/stats', { query: { ...q, currency: reportCurrency() } })
			.then(({ data }) => !cancelled && (stats = data))
			.catch((err) => !cancelled && (error = message(err)))
			.finally(() => !cancelled && (loading = false));

		return () => (cancelled = true);
	});

	function go(c: Partial<Choice>) {
		goto(choiceSearch({ ...choice, ...c }) || page.url.pathname, { reset: false });
	}

	const members = $derived(session.household?.members ?? []);
	const shared = $derived(members.length > 1);
	const cur = $derived(stats?.currency ?? 'RSD');
	const m = (v: number) => money(v, cur);
	const pct = (v: number) => (stats && stats.total > 0 ? Math.round((v / stats.total) * 100) : 0);
	const diff = $derived(stats ? change(stats.total, stats.previous_total) : null);

	const utc = (opts: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat('sr-Latn-RS', { ...opts, timeZone: 'UTC' });
	const dayLabel = utc({ day: 'numeric' });
	const weekLabel = utc({ day: 'numeric', month: 'numeric' });
	const monthLabel = utc({ month: 'short' });
	const longDay = utc({ day: 'numeric', month: 'long', year: 'numeric' });
	const longMonth = utc({ month: 'long', year: 'numeric' });
	const d = (s: string) => new Date(`${s}T00:00:00Z`);

	const bars = $derived(
		(stats?.over_time ?? []).map((p) => {
			const day = d(p.start);
			const label = stats!.bucket === 'day' ? dayLabel.format(day) : stats!.bucket === 'week' ? weekLabel.format(day) : monthLabel.format(day);
			const title = stats!.bucket === 'month' ? longMonth.format(day) : stats!.bucket === 'week' ? `Nedelja od ${longDay.format(day)}` : longDay.format(day);
			return { label, title, value: p.total, text: m(p.total) };
		})
	);

	const maxCategory = $derived(Math.max(1, ...(stats?.by_category ?? []).map((c) => Math.abs(c.total))));
	const maxGroup = $derived(Math.max(1, ...(stats?.by_group ?? []).map((g) => Math.abs(g.total))));
	const maxMember = $derived(Math.max(1, ...(stats?.by_member ?? []).map((x) => x.total)));

	function itemsLink(extra: Record<string, string>): string {
		const sp = new URLSearchParams({ ...extra, from: stats!.period.from, to: stats!.period.to });
		if (choice.owner) sp.set('owner', choice.owner);
		return `/items?${sp}`;
	}

	const foreign = $derived((stats?.by_currency ?? []).filter((c) => c.currency !== cur));

	// "1. dec – 31. dec 2026.", the year once when both ends share it.
	const shortDay = utc({ day: 'numeric', month: 'short' });
	const shortDayYear = utc({ day: 'numeric', month: 'short', year: 'numeric' });
	function rangeText(from: string, to: string): string {
		if (from === to) return shortDayYear.format(d(from));
		const sameYear = from.slice(0, 4) === to.slice(0, 4);
		return `${(sameYear ? shortDay : shortDayYear).format(d(from))} – ${shortDayYear.format(d(to))}`;
	}

	// The NBS publishes rates with four decimals.
	const rateFormat = new Intl.NumberFormat('sr-Latn-RS', { minimumFractionDigits: 4, maximumFractionDigits: 6 });
	const rateText = (middle: string) => rateFormat.format(Number(middle));

	function applyCustom(e: SubmitEvent) {
		e.preventDefault();
		go({ preset: 'custom', offset: 0, from, to });
	}
</script>

<svelte:head><title>Statistika · Sitniš</title></svelte:head>

<h1>Statistika</h1>

<div class="controls stack">
	<div class="chips" role="group" aria-label="Period">
		{#each PRESETS as p (p.id)}
			<button
				type="button"
				class="chip"
				class:on={choice.preset === p.id}
				aria-pressed={choice.preset === p.id}
				onclick={() => go({ preset: p.id, offset: 0 })}>{p.label}</button
			>
		{/each}
	</div>

	<!-- Installments count when paid, or all of a purchase when bought. -->
	<div class="chips" role="group" aria-label="Kada se trošak računa">
		{#each BASES as b (b.id)}
			<button type="button" class="chip" class:on={choice.basis === b.id} aria-pressed={choice.basis === b.id} onclick={() => go({ basis: b.id })}>{b.label}</button>
		{/each}
	</div>

	{#if choice.preset === 'custom'}
		<form class="row custom" onsubmit={applyCustom}>
			<div class="field"><span>Od</span><DateField value={from} onchange={(v) => (from = v)} label="Od" max={to} required /></div>
			<div class="field"><span>Do</span><DateField value={to} onchange={(v) => (to = v)} label="Do" min={from} required /></div>
			<button class="btn">Prikaži</button>
		</form>
	{/if}

	<div class="spread">
		<div class="row nav">
			<button type="button" class="btn small ghost" aria-label="Prethodni period" disabled={!stats} onclick={() => go({ offset: choice.offset - 1 })}>‹</button>
			<span class="range">
				{#if stats}{rangeText(stats.period.from, stats.period.to)}{:else}&nbsp;{/if}
			</span>
			<button type="button" class="btn small ghost" aria-label="Sledeći period" disabled={choice.offset >= 0} onclick={() => go({ offset: choice.offset + 1 })}>›</button>
		</div>
		{#if shared}
			<select class="owner" aria-label="Član domaćinstva" value={choice.owner} onchange={(e) => go({ owner: (e.currentTarget as HTMLSelectElement).value })}>
				<option value="">Svi članovi</option>
				{#each members as mb (mb.user_id)}
					<option value={mb.user_id}>{mb.you ? `${mb.display_name} (vi)` : mb.display_name}</option>
				{/each}
			</select>
		{/if}
	</div>
</div>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if !stats}
	{#if loading}<Skeleton variant="card" />{:else if choice.preset === 'custom'}<p class="muted">Izaberite period.</p>{/if}
{:else}
	<div class="stack" class:dim={loading}>
		<section class="card summary">
			<div class="small muted">Ukupno potrošeno</div>
			<div class="total num"><BigMoney amount={stats.total} currency={cur} /></div>
			<div class="small muted">
				{count(stats.count, 'račun', 'računa', 'računa')}
				{#if diff !== null}
					· <span class:up={diff > 0} class:down={diff < 0}>{diff > 0 ? '+' : ''}{diff} %</span> u odnosu na {rangeText(stats.previous.from, stats.previous.to)} ({m(stats.previous_total)})
				{:else if stats.previous_total === 0}
					· nema troškova za {rangeText(stats.previous.from, stats.previous.to)}
				{/if}
			</div>
		</section>

		{#if stats.count === 0}
			<div class="card"><EmptyState title="Nema troškova u ovom periodu" icon={ChartColumn}>Izaberite drugi period ili skenirajte račun.</EmptyState></div>
		{:else}
			<section class="card stack">
				<h2>Kroz vreme</h2>
				<BarChart {bars} caption={`Potrošnja po ${stats.bucket === 'day' ? 'danima' : stats.bucket === 'week' ? 'nedeljama' : 'mesecima'}`} />
			</section>

			{#if stats.by_group?.length}
				<section class="card stack">
					<h2>Po grupama</h2>
					<ul class="list rows">
						{#each stats.by_group as g (g.fees ? 'fees' : (g.group_id ?? ''))}
							{@const ch = change(g.total, g.previous_total)}
							<li>
								<!-- Plans' fees have no items: their line leads to Obaveze. -->
								<a href={g.fees ? '/obligations' : itemsLink({ category: g.group_id ? `group:${g.group_id}` : 'none' })} class="row-link">
									<span class="name">{g.fees ? FEES_LABEL : g.name || 'Bez kategorije'}</span>
									<span class="num">{m(g.total)}</span>
									<span class="track" aria-hidden="true"><span class="fill" style:width="{(Math.max(0, g.total) / maxGroup) * 100}%" style:background={g.fees ? 'var(--muted)' : groupColorOf(g.group_id)}></span></span>
									<span class="small muted meta">
										{pct(g.total)} %
										{#if ch !== null}· <span class:up={ch > 0} class:down={ch < 0}>{ch > 0 ? '+' : ''}{ch} %</span>{:else if g.previous_total === 0 && g.total > 0}· novo{/if}
									</span>
								</a>
							</li>
						{/each}
					</ul>
				</section>
			{/if}

			<section class="card stack">
				<h2>Po kategorijama</h2>
				<ul class="list rows">
					{#each stats.by_category as c (c.fees ? 'fees' : c.whole_bill ? `whole:${c.group_id}` : (c.category_id ?? ''))}
						{@const ch = change(c.total, c.previous_total)}
						<li>
							<!-- A group's receipts without items: a line of their own, listed with the group's items. Plans' fees lead to Obaveze. -->
							<a href={c.fees ? '/obligations' : itemsLink({ category: c.whole_bill ? `group:${c.group_id}` : (c.category_id ?? 'none') })} class="row-link">
								<span class="name">
									{#if c.fees}{FEES_LABEL}{:else if c.whole_bill}{c.name}<span class="small muted"> · računi bez stavki</span>{:else}{c.name || 'Bez kategorije'}{/if}
								</span>
								<span class="num">{m(c.total)}</span>
								<span class="track" aria-hidden="true"><span class="fill" style:width="{(Math.max(0, c.total) / maxCategory) * 100}%" style:background={c.fees ? 'var(--muted)' : c.whole_bill ? groupColorOf(c.group_id) : colorOf(c.category_id)}></span></span>
								<span class="small muted meta">
									{pct(c.total)} %
									{#if ch !== null}· <span class:up={ch > 0} class:down={ch < 0}>{ch > 0 ? '+' : ''}{ch} %</span>{:else if c.previous_total === 0 && c.total > 0}· novo{/if}
								</span>
							</a>
						</li>
					{/each}
				</ul>
			</section>

			{#if stats.top_merchants.length}
				<section class="card stack">
					<h2>Gde ste najviše potrošili</h2>
					<ol class="list rows merchants">
						{#each stats.top_merchants as mc, i (mc.tax_id || mc.name)}
							<li>
								<a href={itemsLink({ merchant: mc.name })} class="merchant">
									<span class="rank muted">{i + 1}.</span>
									<span class="name">{mc.name}<span class="small muted">{' · '}{count(mc.count, 'račun', 'računa', 'računa')}</span></span>
									<span class="num">{m(mc.total)}</span>
								</a>
							</li>
						{/each}
					</ol>
				</section>
			{/if}

			{#if stats.by_member?.length && !choice.owner}
				<section class="card stack">
					<h2>Po članovima</h2>
					<ul class="list rows">
						{#each stats.by_member as mb (mb.user_id)}
							{@const who = memberName(session.household, mb.user_id)}
							<li class="member">
								<Avatar userID={mb.user_id} version={members.find((x) => x.user_id === mb.user_id)?.photo_version} name={who} />
								<span class="grow">
									<span class="spread"><span>{who}</span><span class="num">{m(mb.total)}</span></span>
									<span class="track" aria-hidden="true"><span class="fill" style:width="{(Math.max(0, mb.total) / maxMember) * 100}%"></span></span>
								</span>
							</li>
						{/each}
					</ul>
				</section>
			{/if}
		{/if}

		{#if stats.rates && foreign.length}
			<section class="note small muted">
				<p>
					{#if stats.rates.first_list_date}
						{cur === 'RSD'
							? 'Iznosi u stranim valutama preračunati su'
							: `Iznosi su preračunati u dinare`} po zvaničnom srednjem kursu NBS na dan svakog troška{cur === 'RSD'
							? ''
							: `, a u ${cur} po današnjem`} (kursne liste od {date(stats.rates.first_list_date)} do {date(
							stats.rates.list_date
						)}). Izvor: Narodna banka Srbije.
					{:else}
						Iznosi u stranim valutama preračunati su po zvaničnom srednjem kursu NBS na dan {date(stats.rates.list_date)}
						(kursna lista br. {stats.rates.nbs_no}). Izvor: Narodna banka Srbije.
					{/if}
				</p>
				<ul>
					{#each foreign as c (c.currency)}
						<li>{money(c.original_total, c.currency)} → {m(c.converted_total)}</li>
					{/each}
				</ul>
				{#if stats.rates.used.length}
					<p>
						{stats.rates.first_list_date ? `Poslednji kurs (${date(stats.rates.list_date)})` : 'Kurs'}: {stats.rates.used
							.map((r) => `${r.unit} ${r.currency} = ${rateText(r.middle)} RSD`)
							.join(' · ')}
					</p>
				{/if}
			</section>
		{/if}

		{#if stats.requested_currency}
			<div class="notice">
				Kurs za {stats.requested_currency} još nije dostupan, pa su iznosi prikazani u dinarima.
			</div>
		{/if}

		{#if stats.unconverted?.length}
			<div class="notice">
				Nije uračunato jer nema kursa:
				{stats.unconverted.map((c) => money(c.original_total, c.currency)).join(', ')}.
			</div>
		{/if}
	</div>
{/if}

<style>
	h2 {
		margin: 0;
		font-size: 1.05rem;
	}

	.controls {
		margin-bottom: 16px;
	}

	.chips {
		display: flex;
		gap: 6px;
		overflow-x: auto;
		scrollbar-width: none;
		padding-bottom: 2px;
	}

	.chip {
		flex: none;
		padding: 6px 12px;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--surface);
		color: var(--muted);
		font: inherit;
		font-size: 0.875rem;
		font-weight: 550;
		cursor: pointer;
	}

	.chip.on {
		border-color: var(--accent);
		background: var(--accent-soft);
		color: var(--accent-strong);
	}

	.custom {
		flex-wrap: wrap;
		align-items: flex-end;
	}

	.nav {
		gap: 4px;
		flex-wrap: nowrap;
	}

	.range {
		min-width: 12ch;
		text-align: center;
		font-weight: 600;
		white-space: nowrap;
	}

	.owner {
		max-width: 220px;
	}

	.dim {
		opacity: 0.6;
		transition: opacity 0.15s;
	}

	.summary .total {
		font-size: 2rem;
		font-weight: 700;
		margin: 2px 0 4px;
	}

	.up {
		color: var(--danger);
		font-weight: 600;
	}

	.down {
		color: var(--accent);
		font-weight: 600;
	}

	.rows {
		margin: 0;
	}

	.row-link {
		display: grid;
		grid-template-columns: 1fr auto;
		gap: 4px 12px;
		padding: 10px 0;
		color: var(--text);
	}

	.row-link:hover,
	.merchant:hover {
		text-decoration: none;
	}

	.row-link:hover .name,
	.merchant:hover .name {
		color: var(--accent);
	}

	.track {
		grid-column: 1 / -1;
		display: block;
		height: 6px;
		border-radius: 3px;
		background: var(--surface-2);
		overflow: hidden;
	}

	.fill {
		display: block;
		height: 100%;
		border-radius: 3px;
		background: var(--accent);
	}

	.meta {
		grid-column: 1 / -1;
	}

	.name {
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.merchant {
		display: grid;
		grid-template-columns: 2ch 1fr auto;
		gap: 10px;
		align-items: baseline;
		padding: 10px 0;
		color: var(--text);
	}

	.member {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 10px 0;
	}

	.member .grow {
		flex: 1;
		display: grid;
		gap: 6px;
	}

	.note p {
		margin: 0 0 4px;
	}

	.note ul {
		margin: 0;
		padding-left: 1.2em;
	}
</style>
