<script lang="ts">
	// Administracija: the instance's health, accounts, invites, mail, jobs
	// and log, for its administrators only (sitnis admin grant). Others
	// are sent home; the server refuses them anyway (403 admin_only).
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import ViewSwitch from '#lib/components/ViewSwitch.svelte';
	import { session } from '#lib/session.svelte.ts';

	let { children } = $props();

	const views = [
		{ id: 'overview', href: '/admin', label: 'Pregled' },
		{ id: 'users', href: '/admin/users', label: 'Korisnici' },
		{ id: 'invites', href: '/admin/invites', label: 'Pozivnice' },
		{ id: 'delivery', href: '/admin/delivery', label: 'Pošta' },
		{ id: 'jobs', href: '/admin/jobs', label: 'Poslovi' },
		{ id: 'backups', href: '/admin/backups', label: 'Rezervne kopije' },
		{ id: 'logs', href: '/admin/logs', label: 'Dnevnik' },
		{ id: 'audit', href: '/admin/audit', label: 'Revizija' }
	];

	const view = $derived(views.find((v) => v.href === page.url.pathname.replace(/\/$/, ''))?.id ?? 'overview');

	$effect(() => {
		if (session.me && !session.me.is_admin) goto('/home', { replace: true });
	});

	// On a phone the tabs scroll sideways: keep the open one in sight.
	let root = $state<HTMLElement>();
	$effect(() => {
		void view;
		root?.querySelector('nav a.on')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
	});
</script>

{#if session.me?.is_admin}
	<div class="admin" bind:this={root}>
		<ViewSwitch section="Administracija" {views} {view} />
		<div class="content">{@render children()}</div>
	</div>
{:else}
	<p class="muted"><span class="spinner"></span> Učitavanje…</p>
{/if}

<style>
	/* Eight tabs don't fit a phone: they scroll sideways, each as wide as
	   its label, instead of widening the page. */
	@media (max-width: 720px) {
		.admin :global(nav.switch.big) {
			overflow-x: auto;
			scrollbar-width: none;
			overscroll-behavior-x: contain;
		}

		.admin :global(nav.switch.big > a) {
			flex: none;
			padding: 0 12px;
		}
	}

	/* What the tabs share, so they read as one place: figure cards with an
	   icon chip, section heads with a count, rows with a leading chip or
	   avatar, status dots and boxed errors. */
	/* More room than the app's default: a card's padding, the space
	   between cards and sections (.stack) all follow --space. */
	.admin {
		--space: 24px;
		--warn: light-dark(#8a4b00, #f5b264);
		--warn-soft: color-mix(in srgb, #d97706 16%, var(--surface));
		--good: var(--accent-strong);
		--good-soft: var(--accent-soft);
		container-type: inline-size;
		padding-bottom: 32px;
	}

	@media (max-width: 720px) {
		.admin {
			--space: 20px;
		}
	}

	.content {
		margin-top: 12px;
	}

	.admin :global(.intro) {
		margin: 0 0 var(--space);
		max-width: 68ch;
		line-height: 1.55;
	}

	/* Figure cards: a chip, the number, what it counts, and a note. */
	.admin :global(.stats) {
		display: grid;
		grid-template-columns: 1fr;
		gap: 18px;
	}

	/* Even rows: two by two, then four (or three of three) in a row. */
	@container (min-width: 460px) {
		.admin :global(.stats) {
			grid-template-columns: repeat(2, 1fr);
		}
	}

	@container (min-width: 600px) {
		.admin :global(.stats:has(> :nth-child(3):last-child)) {
			grid-template-columns: repeat(3, 1fr);
		}
	}

	@container (min-width: 860px) {
		.admin :global(.stats) {
			grid-template-columns: repeat(4, 1fr);
		}

		.admin :global(.stats:has(> :nth-child(3):last-child)) {
			grid-template-columns: repeat(3, 1fr);
		}
	}

	.admin :global(.stat) {
		display: grid;
		grid-template-columns: auto 1fr;
		grid-template-areas: 'chip label' 'chip value' 'sub sub';
		column-gap: 14px;
		row-gap: 2px;
		align-items: center;
		padding: 20px 22px;
		margin: 0;
	}

	.admin :global(.stat > .chip) {
		grid-area: chip;
	}

	.admin :global(.stat > .label) {
		grid-area: label;
		color: var(--muted);
		font-size: 0.8125rem;
		line-height: 1.2;
	}

	.admin :global(.stat > .value) {
		grid-area: value;
		margin: 0;
		font-family: var(--font-amount);
		font-size: 1.375rem;
		font-weight: 650;
		letter-spacing: -0.03em;
		line-height: 1.25;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.admin :global(.stat > .sub) {
		grid-area: sub;
		margin-top: 16px;
		padding-top: 12px;
		border-top: 1px dashed var(--border);
		color: var(--muted);
		font-size: 0.8125rem;
	}

	/* A rounded square with an icon; tinted by what it says. */
	.admin :global(.chip) {
		display: inline-grid;
		place-items: center;
		width: 42px;
		height: 42px;
		border-radius: 12px;
		background: var(--accent-soft);
		color: var(--accent-strong);
		flex: none;
	}

	.admin :global(.chip.sm) {
		width: 36px;
		height: 36px;
		border-radius: 10px;
	}

	.admin :global(.chip.bad) {
		background: var(--danger-soft);
		color: var(--danger);
	}

	.admin :global(.chip.warn) {
		background: var(--warn-soft);
		color: var(--warn);
	}

	.admin :global(.chip.idle) {
		background: var(--surface-2);
		color: var(--muted);
	}

	/* A card's head: an icon and title, a count or control on the right. */
	.admin :global(.cardhead) {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 10px 16px;
	}

	.admin :global(.cardhead h2) {
		display: inline-flex;
		align-items: center;
		gap: 10px;
		margin: 0;
		font-size: 1.0625rem;
	}

	.admin :global(.cardhead h2 .lucide-icon) {
		color: var(--accent);
	}

	.admin :global(.count) {
		display: inline-block;
		min-width: 24px;
		padding: 2px 10px;
		border-radius: 999px;
		background: var(--surface-2);
		color: var(--muted);
		font-family: var(--font-amount);
		font-size: 0.75rem;
		font-weight: 600;
		text-align: center;
	}

	/* Rows: a chip or avatar, what it is, and an action or figure. */
	.admin :global(.rows) {
		list-style: none;
		margin: 0 -12px;
		padding: 0;
	}

	.admin :global(.stack > * + .rows) {
		margin-top: 12px;
	}

	.admin :global(.rows > li) {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) auto;
		align-items: center;
		gap: 16px;
		padding: 16px 12px;
		border-top: 1px solid var(--border);
		border-radius: var(--radius-sm);
	}

	.admin :global(.rows > li:first-child) {
		border-top: 0;
	}

	.admin :global(.rows > li:hover) {
		background: color-mix(in srgb, var(--surface-2) 45%, transparent);
	}

	.admin :global(.rows > li + li:hover),
	.admin :global(.rows > li:hover + li) {
		border-top-color: transparent;
	}

	.admin :global(.rows .body) {
		display: grid;
		gap: 6px;
		min-width: 0;
	}

	.admin :global(.rows .title) {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px 10px;
		font-weight: 600;
		overflow-wrap: anywhere;
	}

	.admin :global(.rows .end) {
		display: flex;
		align-items: center;
		gap: 8px;
		justify-self: end;
		padding-left: 8px;
	}

	/* Narrow: what's at the end goes under the text. */
	@container (max-width: 560px) {
		.admin :global(.rows > li) {
			grid-template-columns: auto minmax(0, 1fr);
		}

		.admin :global(.rows .end) {
			grid-column: 2;
			justify-self: start;
			padding-left: 0;
		}
	}

	/* Small facts in a line, each with its icon. */
	.admin :global(.meta) {
		display: flex;
		flex-wrap: wrap;
		gap: 4px 18px;
		color: var(--muted);
		font-size: 0.8125rem;
	}

	.admin :global(.meta > span) {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		white-space: nowrap;
	}

	.admin :global(.meta .lucide-icon) {
		width: 14px;
		height: 14px;
		opacity: 0.85;
	}

	.admin :global(.badge.bad) {
		background: var(--danger-soft);
		color: var(--danger);
	}

	.admin :global(.badge.warn) {
		background: var(--warn-soft);
		color: var(--warn);
	}

	.admin :global(.badge.good) {
		background: var(--good-soft);
		color: var(--good);
	}

	/* A status: a dot and its word. */
	.admin :global(.status) {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		color: var(--muted);
		font-size: 0.8125rem;
		font-weight: 550;
	}

	.admin :global(.status::before) {
		content: '';
		width: 8px;
		height: 8px;
		border-radius: 50%;
		background: currentColor;
	}

	.admin :global(.status.good) {
		color: var(--good);
	}

	.admin :global(.status.bad) {
		color: var(--danger);
	}

	.admin :global(.status.warn) {
		color: var(--warn);
	}

	.admin :global(.status.live::before) {
		box-shadow: 0 0 0 0 currentColor;
		animation: admin-pulse 1.6s ease-out infinite;
	}

	@keyframes -global-admin-pulse {
		from {
			box-shadow: 0 0 0 0 color-mix(in srgb, currentColor 55%, transparent);
		}
		to {
			box-shadow: 0 0 0 7px transparent;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.admin :global(.status.live::before) {
			animation: none;
		}
	}

	/* An error message as the server gave it. */
	.admin :global(.errbox) {
		margin: 6px 0 0;
		padding: 10px 14px;
		border-radius: var(--radius-sm);
		background: var(--danger-soft);
		color: var(--danger);
		font-family: var(--font-amount);
		font-size: 0.75rem;
		line-height: 1.45;
		overflow-wrap: anywhere;
		white-space: pre-wrap;
	}

	/* A thin bar for a share (cache hits, push services). */
	.admin :global(.meter) {
		height: 6px;
		border-radius: 999px;
		background: var(--surface-2);
		overflow: hidden;
	}

	.admin :global(.meter > span) {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: var(--accent);
	}

	.admin :global(.empty-row) {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 28px 4px 16px;
		color: var(--muted);
	}
</style>
