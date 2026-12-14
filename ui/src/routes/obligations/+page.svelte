<script lang="ts">
	// Obaveze: what's left to pay of the expenses paid in installments,
	// cheques not cashed yet included, by the month each falls due. Personal
	// by default in a shared household, like Početna; the household's with
	// ?scope=household.
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Money from '#lib/components/Money.svelte';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get } from '#lib/api.ts';
	import { dateText, money } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import { byMonth, installmentLabel } from '#lib/plan.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Obligations } from '#lib/types.ts';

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

	function setScope(h: boolean) {
		goto(h ? '?scope=household' : page.url.pathname, { replace: true, reset: false });
	}

	const months = $derived(byMonth(data?.installments ?? []));
	// "januar 2027." for a group's "2027-01".
	const monthTitle = (key: string) =>
		new Intl.DateTimeFormat('sr-Latn-RS', { month: 'long', year: 'numeric', timeZone: 'UTC' }).format(
			new Date(`${key}-01T00:00:00Z`)
		);
	const totalsText = (totals: Map<string, number>) => [...totals].map(([c, v]) => money(v, c)).join(' + ');
</script>

<svelte:head><title>Obaveze · Sitniš</title></svelte:head>

<p><a class="iconic" href="/home"><ArrowLeft size={16} aria-hidden="true" /> Početna</a></p>

<div class="spread head">
	<h1>Obaveze</h1>
	{#if shared}
		<div class="switch" role="group" aria-label="Čije obaveze">
			<button type="button" class:on={!household} aria-pressed={!household} onclick={() => setScope(false)}>Lično</button>
			<button type="button" class:on={household} aria-pressed={household} onclick={() => setScope(true)}>Domaćinstvo</button>
		</div>
	{/if}
</div>
<p class="muted small intro">
	Rate, čekovi i odložena plaćanja koji tek dospevaju. Rata je plaćena kada joj prođe datum; ček koji označite kao „nije unovčen“
	ostaje ovde dok ga ne odznačite.
</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if data}
	<div class="stack" class:dim={loading}>
		{#if data.sums.length}
			<section class="card sums">
				{#each data.sums as s (s.currency)}
					<div>
						<span class="small muted">Ovog meseca</span>
						<div class="num big"><Money amount={s.this_month} currency={s.currency} /></div>
					</div>
					<div>
						<span class="small muted">Ukupno preostalo</span>
						<div class="num big"><Money amount={s.remaining} currency={s.currency} /></div>
					</div>
				{/each}
			</section>
		{/if}

		{#each months as g (g.month)}
			<section>
				<div class="spread section-head">
					<h2>{monthTitle(g.month)}</h2>
					<span class="num small muted">{totalsText(g.totals)}</span>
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
				<EmptyState title="Nema obaveza">
					Kada trošak platite na rate, čekovima ili odloženo, otvorite ga i izaberite „Plaćeno na rate“.
				</EmptyState>
			</div>
		{/each}
	</div>
{:else if loading}
	<Skeleton count={3} />
{/if}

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
		margin: 4px 0 var(--space);
	}

	.dim {
		opacity: 0.6;
		transition: opacity 0.15s;
	}

	/* Side by side while both amounts fit, else one under the other. */
	.sums {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
		gap: 12px;
	}

	.sums > * {
		min-width: 0;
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
