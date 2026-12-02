<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { get } from '#lib/api.ts';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Money from '#lib/components/Money.svelte';
	import { date, money, monthLabel } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import { profile } from '#lib/profile.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import { change } from '#lib/stats.ts';
	import { vocative } from '#lib/vocative.ts';
	import { greeting } from '#lib/greeting.ts';
	import type { Stats } from '#lib/types.ts';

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
		const query = { period: 'calendar_month', owner_id: owner || undefined };
		let cancelled = false;
		loading = true;
		error = '';
		get<Stats>('/stats', { query })
			.then(({ data }) => !cancelled && (stats = data))
			.catch((err) => !cancelled && (error = message(err)))
			.finally(() => !cancelled && (loading = false));

		return () => (cancelled = true);
	});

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
	const categories = $derived((stats?.by_category ?? []).filter((c) => c.total > 0).slice(0, 3));
	const maxCategory = $derived(Math.max(1, ...categories.map((c) => c.total)));

	function withOwner(sp: URLSearchParams): string {
		if (owner) sp.set('owner', owner);
		return sp.toString();
	}

	const statsLink = $derived(`/stats${owner ? `?owner=${owner}` : ''}`);
	const categoryLink = (id: string | undefined) =>
		`/items?${withOwner(new URLSearchParams({ category: id ?? 'none', from: stats!.period.from, to: stats!.period.to }))}`;
</script>

<svelte:head><title>Početna · Sitniš</title></svelte:head>

<div class="head">
	<h1>{firstName ? `${hello.text}, ${firstName}` : hello.text} <span aria-hidden="true">{hello.emoji}</span></h1>
	<p class="muted month">{monthLabel(new Date().toISOString())}</p>
</div>

<div class="row actions">
	<a class="btn primary" href="/scan">Skeniraj račun</a>
	<a class="btn" href="/expenses/new">Dodaj ručno</a>
</div>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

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
			<div class="total num">{money(stats.total, cur)}</div>
			<div class="small muted">
				{#if diff !== null}
					<span class:up={diff > 0} class:down={diff < 0}>{diff > 0 ? '↑' : diff < 0 ? '↓' : ''} {Math.abs(diff)} %</span>
					{diff > 0 ? 'više nego' : diff < 0 ? 'manje nego' : 'isto kao'} {previousText} ({money(stats.previous_total, cur)})
				{:else}
					Nema troškova za {previousText}.
				{/if}
				· <a href={statsLink}>Detaljno →</a>
			</div>
		{:else if loading}
			<p class="muted"><span class="spinner"></span> Učitavanje…</p>
		{/if}
	</section>

	{#if stats && stats.count === 0}
		<div class="card"><EmptyState title="Ovog meseca još nema troškova">Skenirajte račun ili dodajte trošak ručno.</EmptyState></div>
	{:else if stats}
		{#if categories.length}
			<section class="card stack">
				<h2>Najveće kategorije</h2>
				<ul class="list rows">
					{#each categories as c (c.category_id ?? '')}
						<li>
							<a href={categoryLink(c.category_id)} class="row-link">
								<span class="name">{c.name || 'Bez kategorije'}</span>
								<span class="num">{money(c.total, cur)}</span>
								<span class="track" aria-hidden="true"><span class="fill" style:width="{(c.total / maxCategory) * 100}%"></span></span>
							</a>
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		<section class="card stack">
			<h2>Najskuplje stavke</h2>
			{#if stats.top_items?.length}
				<ol class="list rows">
					{#each stats.top_items as it, i (it.id)}
						<li>
							<a href={`/expenses/${it.expense_id}`} class="item">
								<span class="rank muted">{i + 1}.</span>
								<span class="what">
									<span class="name">{it.name}</span>
									<span class="small muted">{it.merchant || 'Bez prodavca'} · {date(it.issued_at)}</span>
								</span>
								<span class="num"><Money amount={it.original_total} currency={it.currency} /></span>
							</a>
						</li>
					{/each}
				</ol>
			{:else}
				<p class="muted">Ovog meseca još nema stavki.</p>
			{/if}
		</section>
	{/if}
</div>

<style>
	.head h1 {
		margin: 0;
	}

	.month {
		margin: 2px 0 0;
		text-transform: capitalize;
	}

	.actions {
		margin: 16px 0 20px;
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

	/* Lično / Domaćinstvo: two joined buttons. */
	.switch {
		display: inline-flex;
		border: 1px solid var(--border);
		border-radius: 999px;
		padding: 2px;
		background: var(--surface-2);
	}

	.switch button {
		border: 0;
		border-radius: 999px;
		padding: 4px 12px;
		background: transparent;
		color: var(--muted);
		font: inherit;
		font-size: 0.9rem;
		cursor: pointer;
	}

	.switch button.on {
		background: var(--accent);
		color: var(--on-accent);
	}

	.switch button:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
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

	.item {
		display: grid;
		grid-template-columns: 2ch 1fr auto;
		gap: 10px;
		align-items: baseline;
		padding: 10px 0;
		color: var(--text);
	}

	.what {
		display: grid;
		min-width: 0;
	}

	.name {
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.row-link:hover,
	.item:hover {
		text-decoration: none;
	}

	.row-link:hover .name,
	.item:hover .name {
		color: var(--accent);
	}
</style>
