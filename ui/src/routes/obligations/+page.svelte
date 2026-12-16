<script lang="ts">
	// Obaveze: what's left to pay, one tab per kind. Installments of
	// expenses paid by card, cheques (those not cashed yet included) and
	// other plans, by the month each falls due; and subscriptions, charged
	// as expenses until cancelled. Personal by default in a shared
	// household, like Početna; the household's with ?scope=household. The
	// tab is ?tab=, and its page ?offset= (20 a page, as Troškovi; the rows
	// are all here, for the totals, so the pages are cut in the browser).
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Plus from '@lucide/svelte/icons/plus';
	import BigMoney from '#lib/components/BigMoney.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Money from '#lib/components/Money.svelte';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import SubscriptionIcon from '#lib/components/SubscriptionIcon.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get } from '#lib/api.ts';
	import { dateText, money } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import { belgradeToday, byMonth, installmentLabel, obligationTabs, sumsByKind, tabOf, type ObligationTab } from '#lib/plan.ts';
	import { rates, sumIn, type SumIn } from '#lib/rates.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import { iconsPending, subscriptionLine, subscriptionSums } from '#lib/subscriptions.ts';
	import type { Obligations } from '#lib/types.ts';
	import { viewCurrency } from '#lib/view.svelte.ts';

	const members = $derived(session.household?.members ?? []);
	const shared = $derived(members.length > 1);
	const me = $derived(members.find((m) => m.you)?.user_id ?? '');
	const household = $derived(page.url.searchParams.get('scope') === 'household');
	const owner = $derived(shared && !household ? me : '');

	let data = $state<Obligations | null>(null);
	let loading = $state(true);
	let error = $state('');

	$effect(() => {
		const query = { owner_id: owner || undefined };
		let cancelled = false;
		loading = true;
		error = '';
		get<Obligations>('/obligations', { query })
			.then(({ data: d }) => !cancelled && (data = d))
			.catch((err) => !cancelled && (error = message(err)))
			.finally(() => !cancelled && (loading = false));

		return () => (cancelled = true);
	});

	// While an icon is fetched, ask again every 2 s for up to 30 s, so the
	// icon takes the globe's place without a reload.
	let polled = 0;
	$effect(() => {
		if (!data || !iconsPending(data.subscriptions) || polled >= 15) return;
		const query = { owner_id: owner || undefined };
		const t = setTimeout(() => {
			polled++;
			get<Obligations>('/obligations', { query })
				.then(({ data: d }) => (data = d))
				.catch(() => {});
		}, 2000);

		return () => clearTimeout(t);
	});

	const today = belgradeToday();
	const installments = $derived(data?.installments ?? []);
	const subscriptions = $derived(data?.subscriptions ?? []);
	const active = $derived(subscriptions.filter((s) => !s.cancelled_at));
	const cancelledSubs = $derived(subscriptions.filter((s) => s.cancelled_at));

	const counts = $derived.by(() => {
		const c: Record<ObligationTab, number> = { kartica: 0, cekovi: 0, pretplate: active.length, drugo: 0 };
		for (const o of installments) c[tabOf(o.method)]++;
		return c;
	});

	const isTab = (t: string | null): t is ObligationTab => obligationTabs.some((x) => x.tab === t);
	// With none in the URL, the first tab with something in it.
	const tab = $derived.by((): ObligationTab => {
		const t = page.url.searchParams.get('tab');
		if (isTab(t)) return t;
		return obligationTabs.find((x) => counts[x.tab] > 0)?.tab ?? 'kartica';
	});

	const PAGE = 20;
	const offset = $derived(Math.max(0, Number(page.url.searchParams.get('offset')) || 0));

	// A new scope or tab starts at its first page, in place of this entry;
	// another page is a new entry, at the top (as Troškovi's).
	function go(params: { scope?: boolean; tab?: ObligationTab; offset?: number }) {
		const q = new URLSearchParams();
		if (params.scope ?? household) q.set('scope', 'household');
		const t = params.tab ?? page.url.searchParams.get('tab');
		if (t) q.set('tab', t);
		if (params.offset) q.set('offset', String(params.offset));
		const s = q.toString();
		const paging = params.offset !== undefined;
		goto(s ? `?${s}` : page.url.pathname, { replace: !paging, reset: paging && params.offset !== offset });
	}

	const setScope = (h: boolean) => go({ scope: h });

	let tabButtons: HTMLButtonElement[] = [];
	function onTabKey(e: KeyboardEvent, i: number) {
		const n = obligationTabs.length;
		const to = e.key === 'ArrowRight' ? (i + 1) % n : e.key === 'ArrowLeft' ? (i + n - 1) % n : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1;
		if (to < 0) return;
		e.preventDefault();
		go({ tab: obligationTabs[to]!.tab });
		tabButtons[to]?.focus();
	}

	const shown = $derived(installments.filter((o) => tabOf(o.method) === tab));
	const rows = $derived(tab === 'pretplate' ? active.length : shown.length);
	const pages = $derived(Math.max(1, Math.ceil(rows / PAGE)));
	// An offset past the end (fewer rows since) shows the last page.
	const current = $derived(Math.min(Math.floor(offset / PAGE) + 1, pages));
	const from = $derived((current - 1) * PAGE);
	// The page's months; a month's total is the whole month's, on every
	// page it spans.
	const monthTotals = $derived(new Map(byMonth(shown).map((g) => [g.month, g.totals])));
	const months = $derived(byMonth(shown.slice(from, from + PAGE)).map((g) => ({ ...g, totals: monthTotals.get(g.month) ?? g.totals })));
	const activePage = $derived(active.slice(from, from + PAGE));
	const sums = $derived(sumsByKind(shown, today));
	const subSums = $derived(subscriptionSums(active, today));

	// "januar 2027." for a group's "2027-01".
	const monthTitle = (key: string) =>
		new Intl.DateTimeFormat('sr-Latn-RS', { month: 'long', year: 'numeric', timeZone: 'UTC' }).format(
			new Date(`${key}-01T00:00:00Z`)
		);
	// Amounts in several currencies as one, in the currency amounts are
	// shown in (as Troškovi's month totals); one with no rate stays apart.
	const inView = (amounts: Iterable<[string, number]>) => sumIn(rates.list, amounts, viewCurrency());
	const totals = $derived({
		thisMonth: inView(sums.map((s) => [s.currency, s.thisMonth])),
		remaining: inView(sums.map((s) => [s.currency, s.remaining]))
	});
	const subTotals = $derived({
		thisMonth: inView(subSums.map((s) => [s.currency, s.thisMonth])),
		monthly: inView(subSums.map((s) => [s.currency, s.monthly]))
	});
	const convertedNote = '* Iznosi u stranim valutama preračunati su po srednjem kursu NBS.';

	const intro: Record<ObligationTab, string> = {
		kartica: 'Rate troškova plaćenih karticom na rate. Rata je plaćena kada joj prođe datum.',
		cekovi: 'Čekovi koji tek dospevaju. Ček koji označite kao „nije unovčen“ ostaje ovde dok ga ne odznačite.',
		pretplate: 'Sitniš svaku pretplatu sam upisuje kao trošak na dan naplate, dok je ne otkažete.',
		drugo: 'Odložena plaćanja i drugi planovi plaćanja koji tek dospevaju.'
	};

	const empty: Record<Exclude<ObligationTab, 'pretplate'>, { title: string; text: string }> = {
		kartica: {
			title: 'Nema rata na karticu',
			text: 'Kada trošak platite karticom na rate, otvorite ga i izaberite „Plaćeno na rate“.'
		},
		cekovi: {
			title: 'Nema čekova',
			text: 'Nema čekova koji čekaju naplatu. Trošak plaćen čekovima označite u njegovom detalju „Plaćeno na rate“.'
		},
		drugo: {
			title: 'Nema drugih obaveza',
			text: 'Trošak plaćen odloženo ili na drugi način u delovima označite u njegovom detalju „Plaćeno na rate“.'
		}
	};
</script>

<svelte:head><title>Obaveze · Sitniš</title></svelte:head>

<p><a class="iconic" href="/home"><ArrowLeft size={16} aria-hidden="true" /> Početna</a></p>

{#snippet total(t: SumIn, label: string)}
	<div>
		<span class="small muted">{label}</span>
		<div class="num big" title={t.main?.converted || t.rest.length ? convertedNote : undefined}>
			{#if t.main}<BigMoney amount={t.main.amount} currency={t.main.currency} suffix={t.main.converted ? ' *' : ''} />{/if}{#if t.rest.length}<span class="rest">{t.main ? ' · ' : ''}{t.rest.join(' · ')}</span>{/if}
		</div>
	</div>
{/snippet}

<div class="spread head">
	<h1>Obaveze</h1>
	<div class="end">
		{#if shared}
			<div class="switch" role="group" aria-label="Čije obaveze">
				<button type="button" class:on={!household} aria-pressed={!household} onclick={() => setScope(false)}>Lično</button>
				<button type="button" class:on={household} aria-pressed={household} onclick={() => setScope(true)}>Domaćinstvo</button>
			</div>
		{/if}
	</div>
</div>

<div class="bar">
	<div class="switch big tabs" role="tablist" aria-label="Vrsta obaveza">
		{#each obligationTabs as t, i (t.tab)}
			<button
				bind:this={tabButtons[i]}
				type="button"
				role="tab"
				id="tab-{t.tab}"
				aria-controls="panel"
				aria-selected={tab === t.tab}
				tabindex={tab === t.tab ? 0 : -1}
				class:on={tab === t.tab}
				onclick={() => go({ tab: t.tab })}
				onkeydown={(e) => onTabKey(e, i)}
			>
				{t.label}
				{#if data && counts[t.tab]}<span class="count num">{counts[t.tab]}</span>{/if}
			</button>
		{/each}
	</div>
	{#if tab === 'pretplate'}
		<a class="btn primary small iconic add" href="/obligations/subscriptions/new"><Plus size={16} aria-hidden="true" /> Dodaj pretplatu</a>
	{/if}
</div>

<div id="panel" role="tabpanel" aria-labelledby="tab-{tab}">
	<p class="muted small intro">{intro[tab]}</p>

	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	{#if data}
		<div class="stack" class:dim={loading}>
			{#if tab === 'pretplate'}
				{#if subSums.length}
					<section class="card sums">
						{@render total(subTotals.thisMonth, 'Ovog meseca')}
						{@render total(subTotals.monthly, 'Mesečno ukupno')}
					</section>
				{/if}

				{#if active.length}
					<ul class="list card flush">
						{#each activePage as s (s.id)}
							<li>
								<a class="row-link" href={`/obligations/subscriptions/${s.id}`}>
									<SubscriptionIcon subscription={s} />
									<span class="what">
										<span class="merchant">{s.name}</span>
										<span class="small muted">{subscriptionLine(s, today)}</span>
									</span>
									<span class="num amount"><Money amount={s.amount} currency={s.currency} /></span>
								</a>
							</li>
						{/each}
					</ul>
				{:else}
					<div class="card">
						<EmptyState title="Nema pretplata">
							Dodajte pretplatu (Netflix, teretana, osiguranje…) i Sitniš će svaki put sam upisati trošak.
						</EmptyState>
					</div>
				{/if}

				{#if cancelledSubs.length && current === pages}
					<details class="cancelled">
						<summary>Otkazane pretplate ({cancelledSubs.length})</summary>
						<ul class="list card flush">
							{#each cancelledSubs as s (s.id)}
								<li>
									<a class="row-link" href={`/obligations/subscriptions/${s.id}`}>
										<SubscriptionIcon subscription={s} />
										<span class="what">
											<span class="merchant">{s.name}</span>
											<span class="small muted">{subscriptionLine(s, today)}</span>
										</span>
										<span class="num amount muted"><Money amount={s.amount} currency={s.currency} /></span>
									</a>
								</li>
							{/each}
						</ul>
					</details>
				{/if}
			{:else}
				{#if sums.length}
					<section class="card sums">
						{@render total(totals.thisMonth, 'Ovog meseca')}
						{@render total(totals.remaining, 'Ukupno preostalo')}
					</section>
				{/if}

				{#each months as g (g.month)}
					{@const t = inView(g.totals)}
					<section>
						<div class="spread section-head">
							<h2>{monthTitle(g.month)}</h2>
							<span class="num small muted" title={t.main?.converted || t.rest.length ? convertedNote : undefined}>
								{#if t.main}{money(t.main.amount, t.main.currency)}{t.main.converted ? ' *' : ''}{/if}{t.rest.length ? (t.main ? ' · ' : '') + t.rest.join(' · ') : ''}
							</span>
						</div>
						<ul class="list card flush">
							{#each g.items as o (`${o.expense_id}-${o.n}`)}
								<li>
									<a class="row-link" href={`/expenses/${o.expense_id}`}>
										<span class="what">
											<span class="merchant">{o.merchant}</span>
											<span class="small muted">
												<span class="nowrap">{dateText(o.due_on)}</span>
												<span class="nowrap">· {installmentLabel(o.method, o.n, o.count)}</span>
												{#if tab === 'drugo'}<span class="nowrap">· {o.method === 'deferred' ? 'odloženo' : 'drugo'}</span>{/if}
												{#if o.uncashed}<span class="nowrap uncashed">· nije unovčen</span>{/if}
												{#if o.count > 1}<span class="nowrap">· do {dateText(o.last_due_on)}</span>{/if}
											</span>
										</span>
										<span class="amounts">
											<span class="num amount"><Money amount={o.amount + o.fee} currency={o.currency} /></span>
											{#if o.fee}<span class="small muted num">naknada {money(o.fee, o.currency)}</span>{/if}
										</span>
									</a>
								</li>
							{/each}
						</ul>
					</section>
				{:else}
					<div class="card">
						<EmptyState title={empty[tab].title}>{empty[tab].text}</EmptyState>
					</div>
				{/each}
			{/if}

			{#if pages > 1}
				<nav class="row pager" aria-label="Strane">
					<button class="btn small" disabled={current <= 1} onclick={() => go({ offset: from - PAGE })}><ChevronLeft size={16} aria-hidden="true" /> Ranije</button>
					<span class="small muted">Strana {current} od {pages}</span>
					<button class="btn small" disabled={current >= pages} onclick={() => go({ offset: from + PAGE })}>Kasnije <ChevronRight size={16} aria-hidden="true" /></button>
				</nav>
			{/if}
		</div>
	{:else if loading}
		<Skeleton count={3} />
	{/if}
</div>

<style>
	h1 {
		margin: 0;
	}

	h2 {
		margin: 0;
		font-size: 1.05rem;
		text-transform: capitalize;
	}

	.head {
		gap: 12px;
		flex-wrap: wrap;
	}

	.intro {
		margin: 0 0 var(--space);
	}

	.end {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-wrap: wrap;
	}

	/* The kinds, and the tab's add button at the end of their row. */
	.bar {
		display: flex;
		align-items: center;
		gap: 12px;
		margin: 20px 0 16px;
	}

	.add {
		flex: none;
		margin-left: auto;
	}

	/* The kinds as Troškovi's views: the shared .switch, a little wider. */
	.tabs {
		display: flex;
		width: fit-content;
		max-width: 100%;
		min-width: 0;
		overflow-x: auto;
		scrollbar-width: none;
	}

	.big > button {
		flex: none;
		gap: 6px;
		padding: 0 14px;
		white-space: nowrap;
	}

	.count {
		min-width: 18px;
		padding: 0 5px;
		border-radius: 999px;
		background: var(--surface-2);
		color: var(--muted);
		font-size: 0.72rem;
		line-height: 18px;
		text-align: center;
	}

	.on .count {
		background: rgb(255 255 255 / 0.22);
		color: inherit;
	}

	/* On phones the kinds share a row of their own evenly, as Troškovi's. */
	@media (max-width: 720px) {
		/* On phones the add button gets the full row under the kinds. */
		.bar {
			flex-direction: column;
			align-items: stretch;
			gap: 8px;
		}

		.add {
			justify-content: center;
			margin-left: 0;
		}

		.tabs {
			width: auto;
		}

		.big > button {
			flex: 1 0 auto;
			padding: 0 8px;
		}
	}

	.pager {
		justify-content: center;
	}

	.cancelled summary {
		cursor: pointer;
		margin-bottom: 8px;
		color: var(--muted);
		font-weight: 550;
	}

	.dim {
		opacity: 0.6;
		transition: opacity 0.15s;
	}

	/* The two totals side by side while both fit, else one under the other. */
	.sums {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
		gap: 12px;
	}

	.sums > :global(*) {
		min-width: 0;
	}

	.rest {
		font-size: 0.875rem;
		font-weight: 550;
	}

	.big {
		font-size: 1.4rem;
		font-weight: 700;
		margin-top: 2px;
		overflow-wrap: anywhere;
	}

	.section-head {
		margin-bottom: 8px;
	}

	.flush {
		padding: 0;
		overflow: hidden;
	}

	.row-link {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px var(--space);
		color: var(--text);
	}

	.row-link:hover {
		background: var(--surface-2);
		text-decoration: none;
	}

	.what {
		display: grid;
		gap: 2px;
		flex: 1;
		min-width: 0;
	}

	.merchant {
		font-weight: 550;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.uncashed {
		color: var(--danger);
	}

	.amounts {
		display: grid;
		justify-items: end;
		gap: 2px;
	}

	.amount {
		font-weight: 600;
	}
</style>
