<script lang="ts">
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import TrendingDown from '@lucide/svelte/icons/trending-down';
	import TrendingUp from '@lucide/svelte/icons/trending-up';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { groupColorOf } from '#lib/categories.svelte.ts';
	import BigMoney from '#lib/components/BigMoney.svelte';
	import { reportCurrency } from '#lib/view.svelte.ts';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get } from '#lib/api.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ExpenseRow from '#lib/components/ExpenseRow.svelte';
	import { count, fromLocalInput, money, monthLabel } from '#lib/format.ts';
	import { memberName } from '#lib/members.ts';
	import { message } from '#lib/messages.ts';
	import { profile } from '#lib/profile.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import { change, FEES_LABEL, segments } from '#lib/stats.ts';
	import { vocative } from '#lib/vocative.ts';
	import { greeting } from '#lib/greeting.ts';
	import TimeOfDay from '#lib/components/TimeOfDay.svelte';
	import type { Expense, ItemDetails, Obligations, Stats } from '#lib/types.ts';

	const LATEST = 5;
	const LEGEND = 4;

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

	// What's left to pay in installments (whoever's the switch says): the
	// largest currency's sums, or none.
	let owed = $state<Obligations['sums'][number] | null>(null);
	$effect(() => {
		const query = { owner_id: owner || undefined };
		let cancelled = false;
		get<Obligations>('/obligations', { query })
			.then(({ data }) => !cancelled && (owed = data.sums[0] ?? null))
			.catch(() => !cancelled && (owed = null));

		return () => (cancelled = true);
	});
	const obligationsLink = $derived(`/obligations${shared && household ? '?scope=household' : ''}`);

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
	<h1>{firstName ? `${hello.text}, ${firstName}` : hello.text} <TimeOfDay time={hello.time} /></h1>
	<p class="muted month">{monthLabel(new Date().toISOString())}</p>
</div>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if firstRun}
	<!-- Nothing in the household yet: the ways to start. -->
	<section class="card welcome">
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
	<div class="stack" class:dim={loading && stats}>
		<section class="card summary">
			<div class="spread">
				<span class="small muted">Potrošeno ovog meseca</span>
				{#if shared}
					<div class="switch" role="group" aria-label="Čiji troškovi">
						<button type="button" class:on={!household} aria-pressed={!household} onclick={() => setScope(false)}>Lično</button>
						<button type="button" class:on={household} aria-pressed={household} onclick={() => setScope(true)}>Domaćinstvo</button>
					</div>
				{/if}
			</div>
			{#if stats}
				<div class="total num"><BigMoney amount={stats.total} currency={cur} /></div>
				<div class="small muted">
					{#if diff !== null}
						<span class="trend" class:up={diff > 0} class:down={diff < 0}>{#if diff > 0}<TrendingUp size={16} aria-hidden="true" />{:else if diff < 0}<TrendingDown size={16} aria-hidden="true" />{/if} {Math.abs(diff)} %</span>
						{diff > 0 ? 'više nego' : diff < 0 ? 'manje nego' : 'isto kao'} {previousText} ({money(stats.previous_total, cur)})
					{:else}
						Nema troškova za {previousText}.
					{/if}
					· <a class="iconic" href={statsLink}>Detaljno <ArrowRight size={16} aria-hidden="true" /></a>
				</div>

				{#if split.length > 1}
					<div class="split">
						<div class="bar" aria-hidden="true">
							{#each split as s (s.line.user_id)}
								<span style:flex-grow={s.share} style:background={memberColor(s.line.user_id)}></span>
							{/each}
						</div>
						<ul class="people">
							{#each split as s (s.line.user_id)}
								{@const m = members.find((x) => x.user_id === s.line.user_id)}
								<li>
									<span class="ring" style:--c={memberColor(s.line.user_id)}>
										<Avatar userID={s.line.user_id} version={m?.photo_version} name={memberName(session.household, s.line.user_id)} size={22} />
									</span>
									<span class="small">
										{m?.you ? 'Vi' : memberName(session.household, s.line.user_id)}
										<span class="muted">{money(s.line.total, cur)} · {s.percent} %</span>
									</span>
								</li>
							{/each}
						</ul>
					</div>
				{/if}
			{:else if loading}
				<Skeleton variant="lines" />
			{/if}
		</section>

		{#if stats && unsorted > 0}
			<section class="card sort">
				<div class="sort-text">
					<strong>{count(unsorted, 'stavka', 'stavke', 'stavki')} ovog meseca {unsorted === 1 ? 'nema' : 'nemaju'} kategoriju</strong>
					<span class="small muted">Svaki vaš izbor pomaže Sitnišu da sledeće račune razvrsta sam.</span>
				</div>
				<a class="btn small primary" href={itemsLink('none')}>Razvrstaj <ArrowRight size={16} aria-hidden="true" /></a>
			</section>
		{/if}

		{#if owed && owed.remaining > 0}
			<section class="card sort">
				<div class="sort-text">
					<strong>Ovog meseca na rate: {money(owed.this_month, owed.currency)}</strong>
					<span class="small muted">Ukupno preostalo {money(owed.remaining, owed.currency)}</span>
				</div>
				<a class="btn small" href={obligationsLink}>Obaveze <ArrowRight size={16} aria-hidden="true" /></a>
			</section>
		{/if}

		{#if stats && stats.count === 0}
			<div class="card"><EmptyState title="Ovog meseca još nema troškova">Skenirajte račun ili dodajte trošak ručno.</EmptyState></div>
		{:else if stats && groups.length}
			<section class="card stack">
				<div class="spread">
					<h2>Na šta ide novac</h2>
					<a class="small iconic" href={statsLink}>Statistika <ArrowRight size={16} aria-hidden="true" /></a>
				</div>
				<!-- The legend below says the same for screen readers and keyboards. -->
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
				{#if more > 0}
					<a class="small" href={statsLink}>+ {count(more, 'ostala grupa', 'ostale grupe', 'ostalih grupa')}</a>
				{/if}
			</section>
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

	.summary .total {
		font-size: 2rem;
		font-weight: 700;
		margin: 6px 0 4px;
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
		border-radius: 7px;
	}

	.bar.groups > a:hover {
		filter: brightness(1.12);
	}

	.split {
		margin-top: 14px;
	}

	.people {
		display: flex;
		flex-wrap: wrap;
		gap: 8px 18px;
		margin: 10px 0 0;
		padding: 0;
		list-style: none;
	}

	.people li {
		display: flex;
		align-items: center;
		gap: 8px;
	}

	.ring {
		display: grid;
		border-radius: 50%;
		box-shadow: 0 0 0 2px var(--c);
	}

	.people .small {
		display: grid;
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
