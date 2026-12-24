<script lang="ts">
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import CircleX from '@lucide/svelte/icons/circle-x';
	import FileX from '@lucide/svelte/icons/file-x';
	import Globe from '@lucide/svelte/icons/globe';
	import History from '@lucide/svelte/icons/history';
	import Search from '@lucide/svelte/icons/search';
	import ShieldCheck from '@lucide/svelte/icons/shield-check';
	import ShieldX from '@lucide/svelte/icons/shield-x';
	import UserRound from '@lucide/svelte/icons/user-round';
	import X from '@lucide/svelte/icons/x';
	import {
		AUDIT_GROUPS,
		auditAction,
		auditName,
		auditReason,
		loadAudit,
		type AuditEvent,
		type AuditQuery,
		type AuditUser
	} from '#lib/admin.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import Toggle from '#lib/components/Toggle.svelte';
	import { message } from '#lib/messages.ts';

	let outcome = $state<AuditQuery['outcome']>('');
	let action = $state('');
	let actor = $state<AuditUser | undefined>(undefined);
	let tokens = $state(false);
	let q = $state('');

	let events = $state<AuditEvent[]>([]);
	let enabled = $state(true);
	let before = $state<string | undefined>(undefined);
	let more = $state(false);
	let loading = $state(false);
	let error = $state('');
	let seq = 0;

	const day = new Intl.DateTimeFormat('sr-Latn-RS', { weekday: 'long', day: 'numeric', month: 'long' });
	const clock = new Intl.DateTimeFormat('sr-Latn-RS', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
	const dayKey = (iso: string) => new Date(iso).toDateString();

	async function load(older = false) {
		const mine = ++seq;
		loading = true;
		error = '';
		try {
			const page = await loadAudit({ outcome, action, actor: actor?.id, tokens, q, before: older ? before : undefined });
			if (mine !== seq) return;
			enabled = page.enabled;
			events = older ? [...events, ...page.events] : page.events;
			before = page.before;
			more = page.more;
		} catch (err) {
			error = message(err);
		} finally {
			if (mine === seq) loading = false;
		}
	}

	let timer: ReturnType<typeof setTimeout> | undefined;
	$effect(() => {
		void outcome;
		void action;
		void actor;
		void tokens;
		void q;
		clearTimeout(timer);
		timer = setTimeout(() => load(), 250);
	});

	const OUTCOMES: { id: AuditQuery['outcome']; label: string }[] = [
		{ id: '', label: 'Sve' },
		{ id: 'success', label: 'Uspelo' },
		{ id: 'denied', label: 'Odbijeno' },
		{ id: 'failure', label: 'Nije uspelo' }
	];

	const OUTCOME_LABEL = { success: 'uspelo', denied: 'odbijeno', failure: 'nije uspelo' } as const;
	const chipClass = (o: AuditEvent['outcome']) => (o === 'success' ? '' : o === 'denied' ? 'bad' : 'warn');

	// A sign-in has no actor yet: the user signing in is who did it.
	const who = (e: AuditEvent) => e.actor ?? (e.action.startsWith('auth.') ? e.user : undefined);
	const whom = (e: AuditEvent) => (e.actor && e.user && e.user.id !== e.actor.id ? e.user : undefined);

	const show = (v: unknown) => (typeof v === 'string' ? v : JSON.stringify(v));
	const facts = (e: AuditEvent) =>
		[
			['Zahtev', e.method && e.path ? `${e.method} ${e.path}` : ''],
			['Odgovor', e.status ? String(e.status) : ''],
			['Razlog', e.reason ?? ''],
			['IP adresa', e.ip ?? ''],
			['Oznaka zahteva', e.request_id ?? ''],
			...Object.entries(e.details ?? {})
				.filter(([k]) => k !== 'user')
				.map(([k, v]) => [k, show(v)])
		].filter(([, v]) => v) as [string, string][];
</script>

<svelte:head><title>Revizija · Administracija · Sitniš</title></svelte:head>

<p class="muted intro">
	Ko je šta uradio: prijave, promene lozinke i dvostepene prijave, nalozi, domaćinstva i svaki zahtev administratora,
	najnovije prvo. Čuva se kao i dnevnik, ne duže od 14 dana.
</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

<section class="card stack" aria-labelledby="audit-title">
	<div class="cardhead">
		<h2 id="audit-title"><History size={20} aria-hidden="true" /> Revizija</h2>
		{#if enabled && events.length}<span class="count">{events.length}{more ? '+' : ''}</span>{/if}
	</div>

	<div class="filters">
		<div class="switch" role="group" aria-label="Ishod">
			{#each OUTCOMES as o (o.id)}
				<button class:on={outcome === o.id} aria-pressed={outcome === o.id} onclick={() => (outcome = o.id)}>{o.label}</button>
			{/each}
		</div>
		<label class="search">
			<Search size={18} aria-hidden="true" />
			<input type="search" bind:value={q} placeholder="Traži, npr. IP adresu ili putanju" aria-label="Događaji koji sadrže" />
		</label>
	</div>

	<div class="filters">
		<div class="groups" role="group" aria-label="Vrsta">
			{#each AUDIT_GROUPS as g (g.id)}
				<button class="pill" class:on={action === g.id} aria-pressed={action === g.id} onclick={() => (action = g.id)}>
					{g.label}
				</button>
			{/each}
		</div>
		<span class="tokens">
			<Toggle checked={tokens} labelledby="tokens-label" onchange={(v) => (tokens = v)} />
			<span id="tokens-label" class="small">Odbijeni tokeni</span>
		</span>
	</div>

	{#if actor}
		<div class="only">
			<Avatar name={auditName(actor)} size={28} />
			<span>Samo što je uradio ili što se tiče korisnika <strong>{auditName(actor)}</strong></span>
			<button class="btn small ghost" onclick={() => (actor = undefined)} aria-label="Prikaži sve korisnike">
				<X size={16} aria-hidden="true" /> Svi
			</button>
		</div>
	{/if}

	{#if !enabled}
		<div class="off">
			<span class="chip sm idle" aria-hidden="true"><FileX size={16} /></span>
			<span>
				Server ne čuva reviziju u datoteci. Postavite <code>APP_LOG_DIR</code> (u Dockeru podrazumevano
				<code>/var/log/sitnis</code>) i ponovo pokrenite server; revizija se čuva pored dnevnika, u
				<code>audit.jsonl</code>.
			</span>
		</div>
	{:else if !events.length && !loading}
		<p class="empty-row"><History size={18} aria-hidden="true" /> Nema događaja za ovaj izbor.</p>
	{:else}
		<ol class="events">
			{#each events as e, i (e.time + i)}
				{@const by = who(e)}
				{@const on = whom(e)}
				{#if i === 0 || dayKey(e.time) !== dayKey(events[i - 1].time)}
					<li class="day"><h3>{day.format(new Date(e.time))}</h3></li>
				{/if}
				<li class="event">
					<details>
						<summary>
							<span class="chip sm {chipClass(e.outcome)}" title={OUTCOME_LABEL[e.outcome]}>
								{#if e.outcome === 'success'}<ShieldCheck size={18} aria-hidden="true" />
								{:else if e.outcome === 'denied'}<ShieldX size={18} aria-hidden="true" />
								{:else}<CircleX size={18} aria-hidden="true" />{/if}
								<span class="sr-only">{OUTCOME_LABEL[e.outcome]}</span>
							</span>
							<span class="body">
								<span class="title">
									{auditAction(e.action)}
									{#if e.outcome !== 'success'}<span class="badge {chipClass(e.outcome)}">{OUTCOME_LABEL[e.outcome]}</span>{/if}
								</span>
								<span class="meta">
									{#if by}
										<span class="person">
											<Avatar name={auditName(by)} size={20} />
											<button
												class="link"
												onclick={(ev) => {
													ev.preventDefault();
													actor = by;
												}}
												aria-label="{auditName(by)}: samo njegovi događaji">{auditName(by)}</button
											>
										</span>
									{:else}
										<span><UserRound aria-hidden="true" /> niko prijavljen</span>
									{/if}
									{#if on}
										<span class="person">
											<ArrowRight aria-hidden="true" />
											<Avatar name={auditName(on)} size={20} />
											{auditName(on)}
										</span>
									{/if}
									{#if e.ip}<span><Globe aria-hidden="true" /> {e.ip}</span>{/if}
									{#if e.outcome !== 'success' && auditReason(e)}<span class="reason">{auditReason(e)}</span>{/if}
								</span>
							</span>
							<span class="end">
								<time class="num muted small" datetime={e.time}>{clock.format(new Date(e.time))}</time>
								<ChevronDown size={16} aria-hidden="true" class="caret" />
							</span>
						</summary>
						<dl class="facts">
							<dt>Radnja</dt>
							<dd><code>{e.action}</code></dd>
							{#each facts(e) as [k, v] (k)}
								<dt>{k}</dt>
								<dd>{v}</dd>
							{/each}
						</dl>
					</details>
				</li>
			{/each}
		</ol>
	{/if}

	{#if loading}<p class="muted"><span class="spinner"></span> Učitavanje…</p>{/if}
	{#if more && !loading}
		<div class="older"><button class="btn small" onclick={() => load(true)}>Učitaj starije</button></div>
	{/if}
</section>

<style>
	.filters {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 14px 18px;
	}

	.search {
		position: relative;
		flex: 1;
		min-width: 220px;
	}

	.search > :global(.lucide-icon) {
		position: absolute;
		top: 50%;
		left: 12px;
		translate: 0 -50%;
		color: var(--muted);
		pointer-events: none;
	}

	.search input {
		width: 100%;
		padding-left: 40px;
		min-height: 44px;
	}

	.groups {
		display: flex;
		flex: 1;
		flex-wrap: wrap;
		gap: 8px;
	}

	.pill {
		padding: 7px 14px;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: transparent;
		color: var(--muted);
		font: inherit;
		font-size: 0.8125rem;
		font-weight: 550;
		cursor: pointer;
	}

	.pill:hover {
		color: var(--text);
		border-color: color-mix(in srgb, var(--accent) 40%, var(--border));
	}

	.pill.on {
		border-color: var(--accent);
		background: var(--accent-soft);
		color: var(--accent-strong);
	}

	.tokens {
		display: inline-flex;
		align-items: center;
		gap: 8px;
	}

	.only {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 12px;
		padding: 12px 16px;
		border-radius: var(--radius-sm);
		background: var(--accent-soft);
		font-size: 0.875rem;
	}

	.only .btn {
		margin-left: auto;
	}

	.off {
		display: flex;
		align-items: center;
		gap: 14px;
		padding: 14px 16px;
		border: 1px dashed var(--border);
		border-radius: var(--radius-sm);
		color: var(--muted);
		font-size: 0.875rem;
	}

	/* Like the shared rows, with a day heading over each day's events. */
	.events {
		margin-bottom: 0;
		margin-inline: -12px;
		padding: 0;
		list-style: none;
	}

	.day {
		padding: 22px 12px 10px;
	}

	.day:first-child {
		padding-top: 4px;
	}

	.day h3 {
		margin: 0;
		color: var(--muted);
		font-size: 0.75rem;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}

	.event {
		border-top: 1px solid var(--border);
		border-radius: var(--radius-sm);
	}

	.day + .event {
		border-top: 0;
	}

	summary {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) auto;
		align-items: center;
		gap: 16px;
		padding: 14px 12px;
		border-radius: var(--radius-sm);
		cursor: pointer;
		list-style: none;
	}

	summary::-webkit-details-marker {
		display: none;
	}

	summary:hover {
		background: color-mix(in srgb, var(--surface-2) 45%, transparent);
	}

	.body {
		display: grid;
		gap: 6px;
		min-width: 0;
	}

	.title {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px 10px;
		font-weight: 600;
	}

	.end {
		display: flex;
		align-items: center;
		gap: 12px;
	}

	.end :global(.caret) {
		color: var(--muted);
		transition: rotate 0.15s;
	}

	details[open] .end :global(.caret) {
		rotate: 180deg;
	}

	.person {
		display: inline-flex;
		align-items: center;
		gap: 8px;
	}

	.link {
		padding: 0;
		border: 0;
		background: none;
		color: var(--text);
		font: inherit;
		font-weight: 550;
		cursor: pointer;
	}

	.link:hover {
		color: var(--accent-strong);
		text-decoration: underline;
	}

	.reason {
		white-space: normal !important;
		overflow-wrap: anywhere;
	}

	.facts {
		display: grid;
		grid-template-columns: max-content minmax(0, 1fr);
		gap: 8px 24px;
		margin: 0 12px 16px 70px;
		padding: 16px 20px;
		border-radius: var(--radius-sm);
		background: color-mix(in srgb, var(--surface-2) 45%, var(--surface));
		font-size: 0.8125rem;
	}

	.facts dt {
		color: var(--muted);
	}

	.facts dd {
		margin: 0;
		font-family: var(--font-amount);
		overflow-wrap: anywhere;
	}

	.older {
		display: flex;
		padding-top: 4px;
		justify-content: center;
	}

	@container (max-width: 560px) {
		summary {
			grid-template-columns: auto minmax(0, 1fr);
		}

		.end {
			grid-column: 2;
		}

		.facts {
			grid-template-columns: minmax(0, 1fr);
			gap: 2px;
			margin-left: 12px;
		}

		.facts dd + dt {
			margin-top: 10px;
		}
	}
</style>
