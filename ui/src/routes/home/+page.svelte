<script lang="ts">
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import TrendingDown from '@lucide/svelte/icons/trending-down';
	import TrendingUp from '@lucide/svelte/icons/trending-up';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { groupColorOf } from '#lib/categories.svelte.ts';
	import BigMoney from '#lib/components/BigMoney.svelte';
	import BarChart from '#lib/components/BarChart.svelte';
	import ChartKind from '#lib/components/ChartKind.svelte';
	import PieChart from '#lib/components/PieChart.svelte';
	import ChartColumn from '@lucide/svelte/icons/chart-column';
	import ChartLine from '@lucide/svelte/icons/chart-line';
	import ChartBarStacked from '@lucide/svelte/icons/chart-bar-stacked';
	import ChartPie from '@lucide/svelte/icons/chart-pie';
	import { chart, showLine, showPie } from '#lib/chart.svelte.ts';
	import Money from '#lib/components/Money.svelte';
	import { belgradeToday } from '#lib/plan.ts';
	import { upcoming } from '#lib/upcoming.ts';
	import { reportCurrency } from '#lib/view.svelte.ts';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get } from '#lib/api.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ExpenseRow from '#lib/components/ExpenseRow.svelte';
	import { count, dateText, fromLocalInput, money, moneyParts, monthLabel } from '#lib/format.ts';
	import { memberName } from '#lib/members.ts';
	import { message } from '#lib/messages.ts';
	import { profile } from '#lib/profile.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import { change, FEES_LABEL, segments, timeBars } from '#lib/stats.ts';
	import { vocative } from '#lib/vocative.ts';
	import { greeting } from '#lib/greeting.ts';
	import TimeOfDay from '#lib/components/TimeOfDay.svelte';
	import type { Expense, ItemDetails, Obligations, Stats } from '#lib/types.ts';
	import { meterLevel, type BudgetOverview } from '#lib/budget.ts';

	const LATEST = 5;
	const LEGEND = 4;
	const DUE = 5;

	const members = $derived(session.household?.members ?? []);
	const shared = $derived(members.length > 1);
	const me = $derived(members.find((m) => m.you)?.user_id ?? '');

	// Personal by default; the household's when ?scope=household. Alone in
	// a household, the two are the same.
	const household = $derived(page.url.searchParams.get('scope') === 'household');
	const owner = $derived(shared && !household ? me : '');

	let stats = $state<Stats | null>(null);
	let loading = $state(true);
	let error = $state('');

	$effect(() => {
		const query = { period: 'calendar_month', owner_id: owner || undefined, currency: reportCurrency() };
		let cancelled = false;
		loading = true;
		error = '';
		get<Stats>('/stats', { query })
			.then(({ data }) => !cancelled && (stats = data))
			.catch((err) => !cancelled && (error = message(err)))
			.finally(() => !cancelled && (loading = false));

		return () => (cancelled = true);
	});

	// The latest expenses (whoever's the switch says); none at all in the
	// household means a first visit.
	let latest = $state<Expense[] | null>(null);
	let latestTotal = $state(-1);
	$effect(() => {
		const query = { owner_id: owner || undefined, limit: LATEST };
		let cancelled = false;
		get<Expense[]>('/expenses', { query })
			.then(({ data, meta }) => {
				if (cancelled) return;
				latest = data;
				latestTotal = meta?.total ?? data.length;
			})
			.catch((err) => !cancelled && (error = message(err)));

		return () => (cancelled = true);
	});
	const firstRun = $derived(latestTotal === 0 && !owner);

	// This month's items nobody has categorized yet.
	let unsorted = $state(0);
	$effect(() => {
		if (!stats) return;
		const { from, to } = stats.period;
		const next = new Date(`${to}T00:00:00Z`);
		next.setUTCDate(next.getUTCDate() + 1);
		const query = {
			uncategorized: true,
			owner_id: owner || undefined,
			from: fromLocalInput(from),
			to: fromLocalInput(next.toISOString().slice(0, 10)),
			limit: 1
		};
		let cancelled = false;
		get<ItemDetails[]>('/items', { query })
			.then(({ meta }) => !cancelled && (unsorted = meta?.total ?? 0))
			.catch(() => !cancelled && (unsorted = 0));

		return () => (cancelled = true);
	});

	// What's left to pay (whoever's the switch says): installments, cheques
	// and subscriptions. Each currency's this_month is what's still to pay
	// by the month's end; the largest currency first.
	let obligations = $state<Obligations | null>(null);
	$effect(() => {
		const query = { owner_id: owner || undefined };
		let cancelled = false;
		get<Obligations>('/obligations', { query })
			.then(({ data }) => !cancelled && (obligations = data))
			.catch(() => !cancelled && (obligations = null));

		return () => (cancelled = true);
	});
	// The currencies with something due by the month's end, the largest
	// first; nothing due shows as zero in the report's currency.
	const dueSums = $derived((obligations?.sums ?? []).filter((x) => x.this_month > 0).sort((a, b) => b.this_month - a.this_month));
	const owed = $derived(dueSums[0] ?? null);
	const owedElse = $derived(dueSums.slice(1));
	// How many characters the one-number cards' figures have, so each is
	// as large as its card allows (see .solo).
	const owedChars = $derived(moneyParts(owed?.this_month ?? 0, owed?.currency ?? 'RSD').number.length);
	// All that's left of the installments, in the currency with the most.
	const owedTotal = $derived(obligations?.sums[0]?.remaining ? obligations.sums[0] : null);
	// Each charge from today to the month's end, soonest first.
	const due = $derived(obligations ? upcoming(obligations, belgradeToday()) : []);
	const obligationsLink = $derived(`/obligations${shared && household ? '?scope=household' : ''}`);

	// The household's budget: always the household's, whichever way the
	// switch is.
	let budget = $state<BudgetOverview | null>(null);
	let budgetLoaded = $state(false);
	$effect(() => {
		const currency = reportCurrency();
		let cancelled = false;
		get<BudgetOverview>('/budget', { query: { currency } })
			.then(({ data }) => !cancelled && (budget = data))
			.catch(() => !cancelled && (budget = null))
			.finally(() => !cancelled && (budgetLoaded = true));

		return () => (cancelled = true);
	});
	// Named so while the rest of the page is the user's own.
	const ofHousehold = $derived(shared && !household ? ' domaćinstva' : '');
	const budgetOver = $derived(!!budget?.budget && budget.remaining < 0);
	const budgetUsed = $derived(budget?.budget ? Math.min(budget.spent / budget.budget.amount, 1) : 0);

	function setScope(h: boolean) {
		goto(h ? '?scope=household' : page.url.pathname, { replace: true, reset: false });
	}

	// By the time of day, checked every minute so an open tab keeps up;
	// addressed in the vocative: "Dobro jutro, Dušane".
	let hello = $state(greeting());
	$effect(() => {
		const t = setInterval(() => (hello = greeting()), 60_000);
		return () => clearInterval(t);
	});
	const firstName = $derived(vocative((profile.data?.display_name ?? '').trim().split(/\s+/)[0] ?? ''));
	const cur = $derived(stats?.currency ?? 'RSD');
	const bars = $derived(stats ? timeBars(stats, (v) => money(v, cur)) : []);
	const diff = $derived(stats ? change(stats.total, stats.previous_total) : null);
	// The previous month as far as today's date (the server cuts it there):
	// "01.–09. nov".
	const dayRange = new Intl.DateTimeFormat('sr-Latn-RS', { day: 'numeric', month: 'short', timeZone: 'UTC' });
	const previousText = $derived(
		stats ? dayRange.formatRange(new Date(`${stats.previous.from}T00:00:00Z`), new Date(`${stats.previous.to}T00:00:00Z`)) : ''
	);

	// The month by group, uncategorized spending and plans' fees last; the
	// legend shows the biggest few.
	type GroupLine = NonNullable<Stats['by_group']>[number];
	const groupKey = (g: GroupLine) => (g.fees ? 'fees' : (g.group_id ?? ''));
	const groupName = (g: GroupLine) => (g.fees ? FEES_LABEL : g.name || 'Bez kategorije');
	const groups = $derived(segments(stats?.by_group ?? [], (g) => !g.group_id));
	const named = $derived(groups.filter((s) => s.line.group_id));
	const legend = $derived([...named.slice(0, LEGEND), ...groups.filter((s) => !s.line.group_id)]);
	const more = $derived(named.length - Math.min(named.length, LEGEND));

	// Who spent what, in the household's view of a shared household.
	const PALETTE = ['var(--accent)', 'var(--cat-transport)', 'var(--cat-clothes)', 'var(--cat-drinks)', 'var(--cat-school)'];
	const split = $derived(shared && household ? segments(stats?.by_member ?? []) : []);
	const memberColor = (id: string) => PALETTE[Math.max(0, members.findIndex((m) => m.user_id === id)) % PALETTE.length];

	function withOwner(sp: URLSearchParams): string {
		if (owner) sp.set('owner', owner);
		return sp.toString();
	}

	const statsLink = $derived(`/stats${owner ? `?owner=${owner}` : ''}`);
	const expensesLink = $derived(`/expenses${owner ? `?owner=${owner}` : ''}`);
	const itemsLink = (category: string) =>
		`/items?${withOwner(new URLSearchParams({ category, from: stats!.period.from, to: stats!.period.to }))}`;
	const groupLink = (g: GroupLine) => (g.fees ? obligationsLink : itemsLink(g.group_id ? `group:${g.group_id}` : 'none'));
</script>

<svelte:head><title>Početna · Sitniš</title></svelte:head>

<div class="head">
	<div>
		<h1>{firstName ? `${hello.text}, ${firstName}` : hello.text} <TimeOfDay time={hello.time} /></h1>
		<p class="muted month">{monthLabel(new Date().toISOString())}</p>
	</div>
	{#if shared && !firstRun}
		<div class="switch" role="group" aria-label="Čiji troškovi">
			<button type="button" class:on={!household} aria-pressed={!household} onclick={() => setScope(false)}>Lično</button>
			<button type="button" class:on={household} aria-pressed={household} onclick={() => setScope(true)}>Domaćinstvo</button>
		</div>
	{/if}
</div>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if firstRun}
	<!-- Nothing in the household yet: the ways to start. -->
	<section class="card glow welcome">
		<h2>Dobro došli u Sitniš</h2>
		<p class="muted">
			Skenirajte QR kod sa fiskalnog računa i Sitniš će sam upisati prodavca, stavke i njihove kategorije. Ovde ćete
			videti koliko ste potrošili, na šta, i poslednje račune.
		</p>
		<div class="starts">
			<a class="btn primary" href="/scan">Skeniraj račun</a>
			<a class="btn" href="/expenses/new">Dodaj ručno</a>
		</div>
		<p class="small muted invite">Imate kod za poziv? <a href="/household#join">Pridružite se domaćinstvu</a> i delite troškove sa ukućanima.</p>
	</section>
{:else}
	<div class="stack home" class:dim={loading && stats}>
		<!-- The month in three numbers: spent, receipts, still to pay. -->
		<div class="figures">
			<section class="card glow figure spent">
				<span class="small muted">Potrošeno ovog meseca</span>
				{#if stats}
					<div class="total num"><BigMoney amount={stats.total} currency={cur} /></div>
					<div class="small muted foot">
						{#if diff !== null}
							<span class="trend" class:up={diff > 0} class:down={diff < 0}>{#if diff > 0}<TrendingUp size={16} aria-hidden="true" />{:else if diff < 0}<TrendingDown size={16} aria-hidden="true" />{/if} {Math.abs(diff)} %</span>
							{diff > 0 ? 'više nego' : diff < 0 ? 'manje nego' : 'isto kao'} {previousText} ({money(stats.previous_total, cur)})
						{:else}
							Nema troškova za {previousText}.
						{/if}
						· <a class="iconic" href={statsLink}>Detaljno <ArrowRight size={16} aria-hidden="true" /></a>
					</div>
				{:else if loading}
					<Skeleton variant="lines" />
				{/if}
			</section>

			<section class="card figure budget" class:glow={budgetOver} class:over={budgetOver}>
				<span class="small muted">{budgetOver ? `Budžet${ofHousehold} je prekoračen za` : `Preostalo od budžeta${ofHousehold}`}</span>
				{#if budget?.budget}
					<!-- In the budget's own currency from the server; Money shows it in
					     the one chosen above, at today's rate. -->
					<div class="total num"><Money amount={Math.abs(budget.remaining)} currency={budget.currency} big /></div>
					<div class={`budget-meter ${meterLevel(budget.spent, budget.budget.amount)}`} aria-hidden="true"><span style:width={`${budgetUsed * 100}%`}></span></div>
					<div class="small muted foot">
						od <span class="nowrap"><Money amount={budget.budget.amount} currency={budget.currency} /></span> · još {count(budget.days_left, 'dan', 'dana', 'dana')} ·
						<a class="iconic" href="/household/budget">Budžet <ArrowRight size={16} aria-hidden="true" /></a>
					</div>
				{:else if budgetLoaded}
					<div class="total none">Nije postavljen</div>
					<a class="small iconic foot" href="/household/budget">Postavite budžet <ArrowRight size={16} aria-hidden="true" /></a>
				{:else}
					<Skeleton variant="lines" />
				{/if}
			</section>

			<section class="card figure solo">
				<span class="small muted">Računi ovog meseca</span>
				{#if stats}
					<div class="total num" style:--chars={String(stats.count).length} style:--unit="0"><span>{stats.count}</span></div>
					<a class="small iconic foot" href={expensesLink}>Svi troškovi <ArrowRight size={16} aria-hidden="true" /></a>
				{:else if loading}
					<Skeleton variant="lines" />
				{/if}
			</section>

			<section class="card figure solo">
				<span class="small muted">Obaveze do kraja meseca</span>
				{#if obligations}
					<div class="total num" style:--chars={owedChars} style:--unit="1">
						{#if owed}<BigMoney amount={owed.this_month} currency={owed.currency} />{:else}<BigMoney amount={0} currency={cur} />{/if}
					</div>
					<div class="small muted foot">
						{#each owedElse as o (o.currency)}<span class="nowrap">+ {money(o.this_month, o.currency)}</span> · {/each}
						{#if owedTotal}na rate ukupno još <span class="nowrap">{money(owedTotal.remaining, owedTotal.currency)}</span> · {/if}
						<a class="iconic" href={obligationsLink}>Obaveze <ArrowRight size={16} aria-hidden="true" /></a>
					</div>
				{:else}
					<Skeleton variant="lines" />
				{/if}
			</section>
		</div>

		{#if stats && unsorted > 0}
			<section class="card sort">
				<div class="sort-text">
					<strong>{count(unsorted, 'stavka', 'stavke', 'stavki')} ovog meseca {unsorted === 1 ? 'nema' : 'nemaju'} kategoriju</strong>
					<span class="small muted">Svaki vaš izbor pomaže Sitnišu da sledeće račune razvrsta sam.</span>
				</div>
				<a class="btn small primary" href={itemsLink('none')}>Razvrstaj <ArrowRight size={16} aria-hidden="true" /></a>
			</section>
		{/if}

		{#if stats && stats.count === 0}
			<div class="card"><EmptyState title="Ovog meseca još nema troškova">Skenirajte račun ili dodajte trošak ručno.</EmptyState></div>
		{:else if stats}
			<div class="pair">
				<section class="card stack fill timeline">
					<div class="spread">
						<h2>Kroz mesec</h2>
						<div class="chart-tools">
							<ChartKind label="Prikaz grafikona" first={{ label: 'Stubići', icon: ChartColumn }} second={{ label: 'Linija', icon: ChartLine }} on={chart.line} set={showLine} />
							<a class="small iconic" href={statsLink}>Statistika <ArrowRight size={16} aria-hidden="true" /></a>
						</div>
					</div>
					<BarChart {bars} line={chart.line} caption="Potrošnja po danima" />
				</section>

				{#if split.length > 1}
					<!-- Who spent what, in the household's view of a shared household. -->
					<section class="card stack fill">
						<h2>Ko je koliko potrošio</h2>
						<ul class="members">
							{#each split as s (s.line.user_id)}
								{@const m = members.find((x) => x.user_id === s.line.user_id)}
								<li>
									<span class="ring" style:--c={memberColor(s.line.user_id)}>
										<Avatar userID={s.line.user_id} version={m?.photo_version} name={memberName(session.household, s.line.user_id)} size={28} />
									</span>
									<span class="who">
										<span class="spread">
											<span class="name">{m?.you ? 'Vi' : memberName(session.household, s.line.user_id)}</span>
											<span class="small muted">{s.percent} %</span>
										</span>
										<span class="meter" aria-hidden="true"><span style:width={`${s.share * 100}%`} style:background={memberColor(s.line.user_id)}></span></span>
										<span class="small muted num">{money(s.line.total, cur)}</span>
									</span>
								</li>
							{/each}
						</ul>
						<div class="spread household-total foot">
							<span class="small muted">Domaćinstvo ukupno</span>
							<span class="num"><Money amount={stats.total} currency={cur} /></span>
						</div>
					</section>
				{/if}
			</div>
		{/if}

		{#if (stats && groups.length && stats.count > 0) || due.length}
			<div class="pair">
				{#if stats && groups.length && stats.count > 0}
					<section class="card stack fill">
						<div class="spread">
							<h2>Na šta ide novac</h2>
							<div class="chart-tools">
								<ChartKind label="Prikaz grafikona" first={{ label: 'Traka', icon: ChartBarStacked }} second={{ label: 'Pita', icon: ChartPie }} on={chart.pie} set={showPie} />
								<a class="small iconic" href={statsLink}>Statistika <ArrowRight size={16} aria-hidden="true" /></a>
							</div>
						</div>
						<!-- The legend says the same for screen readers and keyboards. -->
						{#if chart.pie}
							<div class="pie-row">
								<PieChart
									slices={groups.map((s) => ({
										key: groupKey(s.line),
										label: groupName(s.line),
										share: s.share,
										percent: s.percent,
										text: `${money(s.line.total, cur)} · ${s.percent} %`,
										color: s.line.group_id ? groupColorOf(s.line.group_id) : 'var(--cat-none)',
										href: groupLink(s.line)
									}))}
								/>
								{@render legendList()}
							</div>
						{:else}
							<div class="bar groups" aria-hidden="true">
								{#each groups as s (groupKey(s.line))}
									<a
										tabindex="-1"
										href={groupLink(s.line)}
										style:flex-grow={s.share}
										style:background={s.line.group_id ? groupColorOf(s.line.group_id) : 'var(--cat-none)'}
										title={`${groupName(s.line)}: ${money(s.line.total, cur)} (${s.percent} %)`}
									></a>
								{/each}
							</div>
							{@render legendList()}
						{/if}
						{#snippet legendList()}
							<ul class="legend">
								{#each legend as s (groupKey(s.line))}
									<li>
										<a href={groupLink(s.line)}>
											<span class="dot" aria-hidden="true" style:background={s.line.group_id ? groupColorOf(s.line.group_id) : 'var(--cat-none)'}></span>
											<span class="name" class:muted={!s.line.group_id}>{groupName(s.line)}</span>
											<span class="num">{money(s.line.total, cur)}</span>
											<span class="small muted pct">{s.percent} %</span>
										</a>
									</li>
								{/each}
							</ul>
						{/snippet}
						{#if more > 0}
							<a class="small foot" href={statsLink}>+ {count(more, 'ostala grupa', 'ostale grupe', 'ostalih grupa')}</a>
						{/if}
					</section>
				{/if}

				{#if due.length}
					<!-- What's still to pay this month, soonest first. -->
					<section class="card stack fill">
						<div class="spread">
							<h2>Do kraja meseca</h2>
							<a class="small iconic" href={obligationsLink}>Obaveze <ArrowRight size={16} aria-hidden="true" /></a>
						</div>
						<ul class="due">
							{#each due.slice(0, DUE) as d (d.key)}
								<li>
									<a href={d.href}>
										<span class="what">
											<span class="name">{d.title}</span>
											<span class="small muted">
												<span class="nowrap">{dateText(d.date)}</span>
												<span class="nowrap">· {d.detail}</span>
												{#if d.uncashed}<span class="nowrap uncashed">· nije unovčen</span>{/if}
											</span>
										</span>
										<span class="num"><Money amount={d.amount} currency={d.currency} /></span>
									</a>
								</li>
							{/each}
						</ul>
						{#if due.length > DUE}
							<a class="small foot" href={obligationsLink}>+ još {due.length - DUE}</a>
						{/if}
					</section>
				{/if}
			</div>
		{/if}

		{#if latest?.length}
			<section>
				<div class="spread section-head">
					<h2>Poslednji troškovi</h2>
					<a class="small iconic" href={expensesLink}>Svi troškovi <ArrowRight size={16} aria-hidden="true" /></a>
				</div>
				<ul class="list card flush">
					{#each latest as e (e.id)}
						<li><ExpenseRow expense={e} {shared} member={owner} /></li>
					{/each}
				</ul>
			</section>
		{:else if latest === null}
			<Skeleton count={3} />
		{/if}
	</div>
{/if}

<style>
	.trend {
		display: inline-flex;
		align-items: center;
		gap: 3px;
	}

	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-start;
		justify-content: space-between;
		gap: 12px;
		margin-bottom: var(--space);
	}

	.head h1 {
		margin: 0;
	}

	.month {
		margin: 2px 0 0;
		text-transform: capitalize;
	}

	h2 {
		margin: 0;
	}

	.dim {
		opacity: 0.6;
		transition: opacity 0.15s;
	}

	/* Two cards side by side (or three numbers) where the page is wide
	   enough, one under the other where it isn't. */
	.home {
		container-type: inline-size;
	}

	/* Spent across the top and the budget under it, then receipts and
	   what's still to pay side by side; all four in a row from 700px,
	   the budget right after spent. */
	.figures {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: var(--space);
	}

	.figures .spent,
	.figures .budget {
		grid-column: 1 / -1;
	}

	.figure .total.none {
		font-size: 1.1rem;
		font-weight: 600;
		color: var(--muted);
	}

	.figure .budget-meter {
		justify-self: stretch;
		height: 6px;
		margin-top: 6px;
	}

	.figure.over .total,
	.figure.over > .small {
		color: var(--budget-over);
	}

	/* Each card's label, amount, budget bar and footer on rows shared with
	   the cards beside it, so their amounts sit on one line however the
	   labels wrap; the footer at the bottom. */
	.figure {
		display: grid;
		grid-row: span 4;
		grid-template-rows: subgrid;
		row-gap: 2px;
		justify-items: start;
		min-width: 0;
	}

	.figure > :global(*) {
		min-width: 0;
		max-width: 100%;
	}

	.figure > .small:first-child {
		grid-row: 1;
		align-self: start;
	}

	/* The amount's line is as wide as the card and sizes the amount by
	   it (a card can't be the container: that would turn its subgrid off). */
	.figure > .total {
		grid-row: 2;
		align-self: last baseline;
		justify-self: stretch;
		container-type: inline-size;
	}

	.figure > .budget-meter {
		grid-row: 3;
	}

	.figure > .foot {
		grid-row: 4;
		align-self: end;
	}

	/* As large as the card allows: a six-figure amount and its currency
	   fit in the narrowest card, or a half-width one on a phone. */
	.figure .total > :global(*) {
		font-size: clamp(1.1rem, 13cqi, 2rem);
	}

	.figure .total {
		font-weight: 700;
		margin: 4px 0 2px;
	}

	/* A card with one figure and a link: all centred, the figure large in
	   the room between them. Its size fits its characters (about 0.62em
	   each in the amounts' monospace, the currency about 1.5em more) to
	   the card's width, up to 3rem. */
	.solo {
		justify-items: center;
		text-align: center;
	}

	.solo > .total {
		grid-row: 2 / 4;
		align-self: center;
		margin: 6px 0;
	}

	.figure.solo .total > :global(*) {
		font-size: clamp(1.1rem, calc(100cqi / (var(--chars) * 0.62 + var(--unit) * 1.5 + 0.2)), 3rem);
	}

	.pair {
		display: grid;
		gap: var(--space);
	}

	.pair > * {
		min-width: 0;
	}

	/* Cards side by side are as tall as the tallest: each card's last line
	   (a link, a total) sits at its bottom, and the chart grows to fill. */
	.fill {
		display: flex;
		flex-direction: column;
	}

	.figure .foot,
	.fill .foot {
		margin-top: auto;
		padding-top: 10px;
	}

	/* No height of its own, so it takes only the room the card beside it
	   leaves; never less than BarChart's 180px. */
	.timeline > :global(figure) {
		flex: 1;
		display: flex;
		flex-direction: column;
	}

	.timeline > :global(figure > svg) {
		flex: 1 1 0;
		height: 0;
		min-height: 180px;
	}

	@container (min-width: 700px) {
		.figures {
			grid-template-columns: 1.4fr 1.2fr 1fr 1fr;
		}

		.figures .spent,
		.figures .budget {
			grid-column: auto;
		}

		.pair:has(> :nth-child(2)) {
			grid-template-columns: 3fr 2fr;
		}
	}

	/* Each member: avatar, name and share, a bar, the amount. */
	/* The bottom margin keeps the last member off the total's rule. */
	.members {
		display: grid;
		gap: 14px;
		margin: 0 0 14px;
		padding: 0;
		list-style: none;
	}

	.members li {
		display: flex;
		align-items: center;
		gap: 12px;
	}

	.who {
		flex: 1;
		min-width: 0;
		display: grid;
		gap: 4px;
	}

	.meter {
		display: block;
		height: 8px;
		border-radius: 4px;
		background: var(--surface-2);
		overflow: hidden;
	}

	.meter > span {
		display: block;
		height: 100%;
		border-radius: 4px;
	}

	/* The pie beside its legend, or above it where there's no room. */
	.pie-row {
		display: grid;
		gap: var(--space);
		justify-items: center;
	}

	.pie-row > :global(ul) {
		justify-self: stretch;
	}

	@container (min-width: 700px) {
		.pie-row {
			grid-template-columns: 150px 1fr;
			align-items: center;
		}
	}

	.chart-tools {
		display: flex;
		align-items: center;
		gap: 12px;
	}

	.household-total {
		border-top: 1px solid var(--border);
	}

	/* The charges still to come this month. */
	.due {
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.due li + li {
		border-top: 1px solid var(--border);
	}

	.due a {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 8px 0;
		color: var(--text);
	}

	.due a:hover {
		text-decoration: none;
	}

	.due a:hover .name {
		color: var(--accent);
	}

	.what {
		flex: 1;
		min-width: 0;
		display: grid;
	}

	.uncashed {
		color: var(--danger);
	}

	.nowrap {
		white-space: nowrap;
	}

	.up {
		color: var(--danger);
		font-weight: 600;
	}

	.down {
		color: var(--accent);
		font-weight: 600;
	}

	/* Bars split into segments: who spent, on what. */
	.bar {
		display: flex;
		gap: 2px;
		height: 10px;
		border-radius: 5px;
		overflow: hidden;
		background: var(--surface-2);
	}

	.bar > * {
		display: block;
		min-width: 3px;
	}

	.bar.groups {
		height: 14px;
		margin-bottom: 8px;
		border-radius: 7px;
	}

	.bar.groups > a:hover {
		filter: brightness(1.12);
	}

	.ring {
		display: grid;
		border-radius: 50%;
		box-shadow: 0 0 0 2px var(--c);
	}

	.legend {
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.legend a {
		display: grid;
		/* The last column just fits "100 %". */
		grid-template-columns: 10px 1fr auto 4.4ch;
		align-items: center;
		gap: 8px;
		padding: 8px 0;
		color: var(--text);
	}

	.legend li + li {
		border-top: 1px solid var(--border);
	}

	.legend a:hover {
		text-decoration: none;
	}

	.legend a:hover .name {
		color: var(--accent);
	}

	.dot {
		width: 10px;
		height: 10px;
		border-radius: 50%;
	}

	.name {
		font-weight: 500;
		min-width: 0;
		overflow-wrap: anywhere;
	}

	.pct {
		text-align: right;
		white-space: nowrap;
	}

	/* What's waiting to be categorized: a slim card with one action. */
	.sort {
		display: flex;
		align-items: center;
		gap: 12px;
		border-left: 4px solid var(--accent);
	}

	.sort-text {
		flex: 1;
		min-width: 0;
		display: grid;
		gap: 2px;
	}

	.section-head {
		margin-bottom: 8px;
	}

	.flush {
		padding: 0;
		overflow: hidden;
	}

	/* The ways to start, evenly apart; joining a household, another way
	   in, a little further. */
	.welcome {
		display: grid;
		gap: 14px;
	}

	.welcome > * {
		margin: 0;
	}

	.welcome h2 {
		font-size: 1.3rem;
	}

	.welcome .invite {
		margin-top: 4px;
	}

	.starts {
		display: flex;
		flex-wrap: wrap;
		gap: 10px;
	}

	@media (max-width: 720px) {
		.sort {
			flex-wrap: wrap;
		}

		.sort .btn {
			flex: 1 1 100%;
		}

		.starts .btn {
			flex: 1 1 100%;
		}
	}
</style>
