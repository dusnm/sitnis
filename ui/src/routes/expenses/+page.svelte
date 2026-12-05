<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get } from '#lib/api.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ExpensesHeader from '#lib/components/ExpensesHeader.svelte';
	import Money from '#lib/components/Money.svelte';
	import { profile } from '#lib/profile.svelte.ts';
	import { convert, displayCurrency, rates } from '#lib/rates.svelte.ts';
	import { count, date, initials, money, monthKey, monthLabel } from '#lib/format.ts';
	import { memberName } from '#lib/members.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Expense, PageMeta } from '#lib/types.ts';

	const PAGE = 20;

	// The member and the page live in the URL, so they survive a reload
	// and the back button.
	const owner = $derived(page.url.searchParams.get('owner') ?? '');
	const offset = $derived(Math.max(0, Number(page.url.searchParams.get('offset')) || 0));

	let expenses = $state<Expense[]>([]);
	let meta = $state<PageMeta | null>(null);
	let loading = $state(true);
	let error = $state('');

	$effect(() => {
		const query = { owner_id: owner || undefined, limit: PAGE, offset: offset || undefined };
		loading = true;
		error = '';

		let cancelled = false;
		get<Expense[]>('/expenses', { query })
			.then(({ data, meta: m }) => {
				if (cancelled) return;
				expenses = data;
				meta = m ?? null;
			})
			.catch((err) => {
				if (!cancelled) error = message(err);
			})
			.finally(() => {
				if (!cancelled) loading = false;
			});

		return () => (cancelled = true);
	});

	function go(o: string, off = 0) {
		const sp = new URLSearchParams();
		if (o) sp.set('owner', o);
		if (off) sp.set('offset', String(off));
		const qs = sp.toString();
		goto(qs ? `?${qs}` : page.url.pathname, { reset: off !== offset });
	}

	const total = $derived(meta?.total ?? 0);
	const pages = $derived(Math.max(1, Math.ceil(total / PAGE)));
	const current = $derived(Math.floor(offset / PAGE) + 1);

	// Months, newest first, each with its expenses and totals per currency.
	// A month cut by the page's edge has no total: it would be part of one.
	const months = $derived.by(() => {
		const out: { key: string; label: string; expenses: Expense[]; totals: Map<string, number>; partial: boolean }[] = [];
		for (const e of expenses) {
			const key = monthKey(e.issued_at);
			let m = out.at(-1);
			if (!m || m.key !== key) {
				m = { key, label: monthLabel(e.issued_at), expenses: [], totals: new Map(), partial: false };
				out.push(m);
			}

			m.expenses.push(e);
			m.totals.set(e.currency, (m.totals.get(e.currency) ?? 0) + e.total);
		}

		if (out.length && offset > 0) out[0].partial = true;
		if (out.length && offset + expenses.length < total) out[out.length - 1].partial = true;

		return out;
	});

	// A month's total in the user's currency; amounts without a rate are
	// added after it in their own currency.
	function monthTotal(totals: Map<string, number>): string {
		const target = displayCurrency(rates.list, profile.data?.currency);
		let sum = 0;
		let converted = false;
		const rest: string[] = [];
		for (const [cur, t] of totals) {
			const v = convert(rates.list, t, cur, target);
			if (v === null) rest.push(money(t, cur));
			else {
				sum += v;
				converted ||= cur !== target;
			}
		}

		const main = rest.length < totals.size ? money(sum, target) + (converted ? ' *' : '') : '';
		return [main, ...rest].filter(Boolean).join(' · ');
	}

	const members = $derived(session.household?.members ?? []);
	const shared = $derived(members.length > 1);
</script>

<svelte:head><title>Troškovi · Sitniš</title></svelte:head>

<ExpensesHeader view="expenses">
	{#snippet extra()}
		{#if shared}
			<select class="owner" aria-label="Član domaćinstva" value={owner} onchange={(e) => go((e.currentTarget as HTMLSelectElement).value)}>
				<option value="">Svi članovi</option>
				{#each members as mb (mb.user_id)}
					<option value={mb.user_id}>{mb.you ? `${mb.display_name} (ti)` : mb.display_name}</option>
				{/each}
			</select>
		{/if}
	{/snippet}
</ExpensesHeader>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if loading && !expenses.length}
	<p class="muted"><span class="spinner"></span> Učitavanje…</p>
{:else if !expenses.length && !error}
	<div class="card">
		{#if owner}
			<EmptyState title="Nema troškova">Ovaj član još nije dodao nijedan trošak.</EmptyState>
		{:else}
			<EmptyState title="Još nema troškova">
				Skenirajte QR kod sa fiskalnog računa ili <a href="/expenses/new">dodajte trošak ručno</a>.
			</EmptyState>
		{/if}
	</div>
{:else}
	<div class="stack" class:dim={loading}>
		{#each months as m (m.key)}
			<section>
				<div class="spread month">
					<h2>{m.label}</h2>
					{#if !m.partial}
						<span
							class="num muted"
							title={m.totals.size > 1 || !m.totals.has(profile.data?.currency ?? 'RSD')
								? '* Iznosi u stranim valutama preračunati su po srednjem kursu NBS.'
								: undefined}
						>
							{monthTotal(m.totals)}
						</span>
					{/if}
				</div>
				<ul class="list card flush">
					{#each m.expenses as e (e.id)}
						<li>
							<a class="expense" href={`/expenses/${e.id}`}>
								{#if shared}
									<Avatar
										userID={e.owner_id}
										version={session.household?.members.find((m) => m.user_id === e.owner_id)?.photo_version}
										name={memberName(session.household, e.owner_id)}
										title={memberName(session.household, e.owner_id)}
									/>
								{/if}
								<span class="what">
									<span class="merchant">{e.merchant || 'Račun se učitava…'}</span>
									<span class="small muted">
										{date(e.issued_at)}
										{#if e.items.length}· {count(e.items.length, 'stavka', 'stavke', 'stavki')}{/if}
										{#if !e.invoice_number}· ručno{/if}
									</span>
								</span>
								<span class="num amount" class:refund={e.total < 0}><Money amount={e.total} currency={e.currency} /></span>
							</a>
						</li>
					{/each}
				</ul>
			</section>
		{/each}

		{#if pages > 1}
			<nav class="row pager" aria-label="Strane">
				<button class="btn small" disabled={current <= 1 || loading} onclick={() => go(owner, offset - PAGE)}>← Novije</button>
				<span class="small muted">Strana {current} od {pages}</span>
				<button class="btn small" disabled={current >= pages || loading} onclick={() => go(owner, offset + PAGE)}>Starije →</button>
			</nav>
		{/if}
	</div>
{/if}

<style>
	.month {
		margin-bottom: 8px;
	}

	.owner {
		max-width: 200px;
		min-width: 0;
	}

	/* Beside the switch and Dodaj ručno on a phone. */
	@media (max-width: 720px) {
		.owner {
			max-width: 120px;
			min-height: 32px;
			padding-top: 0;
			padding-bottom: 0;
			font-size: 0.875rem;
		}
	}

	.pager {
		justify-content: center;
	}

	.dim {
		opacity: 0.6;
		transition: opacity 0.15s;
	}

	.month h2 {
		margin: 0;
		text-transform: capitalize;
	}

	.flush {
		padding: 0;
		overflow: hidden;
	}

	.expense {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px var(--space);
		color: var(--text);
	}

	.expense:hover {
		background: var(--surface-2);
		text-decoration: none;
	}

	.what {
		display: grid;
		flex: 1;
		min-width: 0;
	}

	.merchant {
		font-weight: 550;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.amount {
		font-weight: 600;
	}

	.refund {
		color: var(--accent);
	}
</style>
