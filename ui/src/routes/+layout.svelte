<script lang="ts">
	// Catches the browser's one-time install offer for Podešavanja.
	import '#lib/install.svelte.ts';
	import '@fontsource-variable/ibm-plex-sans/wght.css';
	import '@fontsource/ibm-plex-mono/400.css';
	import '@fontsource/ibm-plex-mono/600.css';
	import '@fontsource/ibm-plex-mono/700.css';
	import '../app.css';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { loadCategories, resetCategories } from '#lib/categories.svelte.ts';
	import { initials } from '#lib/format.ts';
	import { emailGated, gateRedirect } from '#lib/email.ts';
	import { loadHousehold, loadMe, session, signOut } from '#lib/session.svelte.ts';
	import { apply, loadSettings } from '#lib/settings.svelte.ts';
	import { clearPhotos } from '#lib/avatars.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
	import { loadProfile, profile, setProfile } from '#lib/profile.svelte.ts';
	import { loadRates, resetRates } from '#lib/rates.svelte.ts';
	import { inbox, refreshUnread } from '#lib/inbox.svelte.ts';
	import { showSecondary, view } from '#lib/view.svelte.ts';

	let { children } = $props();

	// Sign-in pages, for the signed out only; open pages, for everyone; the
	// pages of links from mail, for everyone and shown like the sign-in pages.
	const publicPaths = ['/login', '/register', '/forgot-password'];
	const openPaths = ['/about'];
	const mailPaths = ['/verify-email', '/confirm-email', '/reset-password'];
	const isPublic = $derived(publicPaths.includes(page.url.pathname));
	const isOpen = $derived(openPaths.includes(page.url.pathname));
	const isMail = $derived(mailPaths.includes(page.url.pathname));
	// An unconfirmed address blocks the app (when the server sends email).
	const gated = $derived(session.signedIn && emailGated(session.me));

	// Signed out: only the sign-in pages. Signed in: not those.
	$effect(() => {
		if (!session.signedIn && !isPublic && !isOpen && !isMail) {
			const next = page.url.pathname + page.url.search;
			goto(`/login${next !== '/' ? `?next=${encodeURIComponent(next)}` : ''}`, { replace: true });
		} else if (session.signedIn && isPublic) {
			// Signing in sets the session before the sign-in page navigates,
			// so this runs first: go where the sign-in page was asked to.
			const n = page.url.searchParams.get('next');
			goto(n && n.startsWith('/') && !n.startsWith('//') ? n : '/home', { replace: true });
		} else if (session.signedIn) {
			const to = gateRedirect(page.url.pathname, session.me);
			if (to) goto(to, { replace: true });
		}
	});

	// Whether the address must be confirmed first: on signing in.
	$effect(() => {
		if (session.signedIn) untrack(() => loadMe().catch(() => {}));
	});

	// Runs when signing in or out, and when the address gets confirmed,
	// only: the loaders read and write state that mustn't make this run
	// again. An unconfirmed account loads only what the server allows it.
	$effect(() => {
		const signedIn = session.signedIn;
		const blocked = gated;
		untrack(() => {
			if (signedIn) {
				loadSettings().catch(() => {});
				loadProfile().catch(() => {});
				if (blocked) return;
				loadHousehold().catch(() => {});
				loadCategories().catch(() => {});
				loadRates();
				refreshUnread();
			} else {
				inbox.unread = 0;
				resetCategories();
				setProfile(null);
				clearPhotos();
				resetRates();
			}
		});
	});

	// The unread badge, and the profile and household (names and photos
	// changed on another device): again whenever the app comes back to the
	// screen. The badge also when the service worker shows a push. A tapped push may ask to open a
	// page when the worker can't navigate this one itself.
	$effect(() => {
		if (!session.signedIn) return;

		const visible = () => {
			if (document.visibilityState !== 'visible') return;
			// The address may have been confirmed on another device.
			loadMe().catch(() => {});
			loadProfile().catch(() => {});
			if (gated) return;
			refreshUnread();
			loadHousehold().catch(() => {});
		};
		const message = (e: MessageEvent) => {
			if (e.data?.type === 'notification') refreshUnread();
			if (e.data?.type === 'open' && typeof e.data.url === 'string' && e.data.url.startsWith('/')) goto(e.data.url);
		};

		document.addEventListener('visibilitychange', visible);
		navigator.serviceWorker?.addEventListener('message', message);

		return () => {
			document.removeEventListener('visibilitychange', visible);
			navigator.serviceWorker?.removeEventListener('message', message);
		};
	});

	// The cookie's settings were applied before paint (app.html); this also
	// sets the toolbar color.
	apply();

	// Phone tab icons: 24×24 line drawings in currentColor, so they take the
	// text color, and the accent on the active tab.
	const tabs = [
		{
			href: '/home',
			label: 'Početna',
			// A dashboard: four rounded tiles.
			icon: 'M4 5a1 1 0 0 1 1-1h5a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1Z M13 5a1 1 0 0 1 1-1h5a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1h-5a1 1 0 0 1-1-1Z M4 14a1 1 0 0 1 1-1h5a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1Z M13 14a1 1 0 0 1 1-1h5a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1h-5a1 1 0 0 1-1-1Z'
		},
		{
			href: '/expenses',
			// Stavke (/items) and Kategorije (/categories) are its other views.
			also: ['/items', '/categories'],
			label: 'Troškovi',
			// A receipt with a torn edge.
			icon: 'M6 3h12v18l-2-1.5-2 1.5-2-1.5-2 1.5-2-1.5L6 21Z M9.5 8h5 M9.5 12h5 M9.5 16h3'
		},
		{
			href: '/scan',
			label: 'Skeniraj',
			// A viewfinder around a barcode (one bar drawn twice, so it's wider).
			icon: 'M4 8V6a2 2 0 0 1 2-2h2 M16 4h2a2 2 0 0 1 2 2v2 M20 16v2a2 2 0 0 1-2 2h-2 M8 20H6a2 2 0 0 1-2-2v-2 M7.5 9v6 M10.5 9v6 M11.3 9v6 M14.3 9v6 M17 9v6'
		},
		{
			href: '/stats',
			label: 'Statistika',
			// Bars on a baseline.
			icon: 'M4 20h16 M7 16v-4 M12 16V6 M17 16v-7'
		}
	];

	// The phone's bottom bar: the tabs with Skeniraj in the middle as a
	// raised round button, and the inbox (the header's bell on desktop) last.
	const bell = 'M6 16.5V11a6 6 0 0 1 12 0v5.5l1.5 2h-15Z M10 21a2.2 2.2 0 0 0 4 0';
	const phoneTabs = $derived([
		...tabs.map((t) => ({ ...t, main: t.href === '/scan', inbox: false })),
		{ href: '/inbox', label: 'Obaveštenja', icon: bell, main: false, inbox: true }
	]);

	const under = (href: string) => page.url.pathname === href || page.url.pathname.startsWith(href + '/');
	const active = (t: { href: string; also?: string[] }) => under(t.href) || !!t.also?.some(under);
	let menuOpen = $state(false);
	let userMenu = $state<HTMLElement>();

	// The avatar menu closes on a click or tap anywhere outside it, on
	// Escape, and when a page opens.
	function outside(e: PointerEvent) {
		if (menuOpen && userMenu && !userMenu.contains(e.target as Node)) menuOpen = false;
	}

	function escape(e: KeyboardEvent) {
		if (menuOpen && e.key === 'Escape') menuOpen = false;
	}

	$effect(() => {
		page.url.pathname;
		menuOpen = false;
	});
</script>

<svelte:window onpointerdown={outside} onkeydown={escape} />

<!-- See .remove-blur in app.css: keeps iOS from blurring the top of the
     installed app. Draws nothing. -->
<div class="remove-blur" aria-hidden="true"></div>

{#if session.signedIn && !isPublic && !isMail && !gated}
	<header class="top">
		<div class="inner">
			<a class="brand" href="/home"><img class="logo" src="/favicon.svg" alt="" width="28" height="28" /> Sitniš</a>
			<nav class="desktop" aria-label="Glavni meni">
				{#each tabs as t (t.href)}
					<a href={t.href} class:active={active(t)}>{t.label}</a>
				{/each}
			</nav>
			<div class="tools">
			{#if profile.data?.secondary_currency}
				{@const primary = profile.data.currency}
				{@const secondary = profile.data.secondary_currency}
				<div class="switch" role="group" aria-label="Valuta iznosa">
					<button type="button" aria-pressed={!view.secondary} title={`Iznosi u ${primary}`} onclick={() => showSecondary(false)}>{primary}</button>
					<button type="button" aria-pressed={view.secondary} title={`Iznosi u ${secondary}`} onclick={() => showSecondary(true)}>{secondary}</button>
				</div>
			{/if}
			<a class="round add" href="/expenses/new" class:active={under('/expenses/new')} aria-label="Dodaj ručno" title="Dodaj ručno">
				<svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true"><path d="M12 5v14 M5 12h14" /></svg>
			</a>
			<a class="round bell" href="/inbox" class:active={under('/inbox')} aria-label={inbox.unread ? `Obaveštenja: ${inbox.unread} nepročitano` : 'Obaveštenja'}>
				<svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true"><path d="M6 16.5V11a6 6 0 0 1 12 0v5.5l1.5 2h-15Z M10 21a2.2 2.2 0 0 0 4 0" /></svg>
				{#if inbox.unread}<span class="badge">{inbox.unread > 9 ? '9+' : inbox.unread}</span>{/if}
			</a>
			<div class="user" bind:this={userMenu}>
				<button class="btn ghost small" onclick={() => (menuOpen = !menuOpen)} aria-expanded={menuOpen} aria-haspopup="menu" aria-label="Korisnički meni">
					<Avatar userID={session.userID} version={profile.data?.photo_version} name={session.name} />
					<span class="name">{session.name}</span>
				</button>
				{#if menuOpen}
					<div class="menu card" role="menu">
						<a class="btn ghost small" role="menuitem" href="/household" onclick={() => (menuOpen = false)}>Domaćinstvo</a>
						<a class="btn ghost small" role="menuitem" href="/reports" onclick={() => (menuOpen = false)}>Izveštaji</a>
						<a class="btn ghost small" role="menuitem" href="/settings" onclick={() => (menuOpen = false)}>Podešavanja</a>
						<button class="btn ghost small" role="menuitem" onclick={() => { menuOpen = false; signOut(); }}>Odjavi se</button>
					</div>
				{/if}
			</div>
			</div>
		</div>
	</header>

	<main class="page">
		{@render children()}
		{@render footer()}
	</main>

	<nav class="tabs" aria-label="Glavni meni">
		{#each phoneTabs as t (t.href)}
			<a
				href={t.href}
				class:active={active(t)}
				class:main={t.main}
				aria-label={t.inbox && inbox.unread ? `Obaveštenja: ${inbox.unread} nepročitano` : undefined}
			>
				<span class="icon" aria-hidden="true">
					<svg viewBox="0 0 24 24" width="24" height="24"><path d={t.icon} /></svg>
					{#if t.inbox && inbox.unread}<span class="badge">{inbox.unread > 9 ? '9+' : inbox.unread}</span>{/if}
				</span>
				<span>{t.label}</span>
			</a>
		{/each}
	</nav>
{:else if isPublic || isMail}
	<main class="auth">
		{@render children()}
		{@render footer()}
	</main>
{:else if isOpen || gated}
	<!-- Signed in with an unconfirmed address (settings, about): the way back is the confirmation. -->
	{@const home = gated ? '/verify-email' : '/login'}
	<header class="top">
		<div class="inner">
			<a class="brand" href={home}><img class="logo" src="/favicon.svg" alt="" width="28" height="28" /> Sitniš</a>
			<a class="btn small" href={home}>{gated ? 'Potvrda adrese' : 'Prijava'}</a>
		</div>
	</header>
	<main class="page open">
		{@render children()}
		{@render footer()}
	</main>
{/if}

<ConfirmDialog />

{#snippet footer()}
	<footer class="foot small muted">
		<a href="/about">O aplikaciji</a>
		<span aria-hidden="true">·</span>
		<span>MIT licenca</span>
		<span aria-hidden="true">·</span>
		<span>© 2026 Dušan Mitrović</span>
	</footer>
{/snippet}

<style>
	/* The bar takes the accent (app.css --bar-*). */
	.top {
		position: sticky;
		top: 0;
		z-index: 10;
		background: var(--bar-bg);
		color: var(--bar-text);
		border-bottom: 1px solid light-dark(transparent, color-mix(in srgb, var(--accent) 30%, var(--border)));
		/* Installed on iOS, the page runs under the status bar. */
		padding-top: env(safe-area-inset-top);
	}

	.inner {
		max-width: 960px;
		margin: 0 auto;
		padding: 10px var(--space);
		display: flex;
		align-items: center;
		gap: 24px;
	}

	.brand {
		display: flex;
		align-items: center;
		gap: 8px;
		font-weight: 700;
		color: var(--bar-text);
		font-size: 1.1rem;
	}

	.brand:hover {
		text-decoration: none;
	}

	.logo {
		display: block;
		width: 28px;
		height: 28px;
		border-radius: 6px;
	}

	.desktop {
		display: flex;
		gap: 4px;
		flex: 1;
	}

	.desktop a {
		padding: 6px 12px;
		border-radius: var(--radius-sm);
		color: var(--bar-muted);
		font-weight: 550;
	}

	.desktop a:hover {
		background: var(--bar-hover);
		color: var(--bar-text);
		text-decoration: none;
	}

	.desktop a.active {
		color: var(--bar-active);
		background: var(--bar-hover);
	}

	/* The avatar button and the bell take the bar's colors. */
	.user > .btn {
		color: var(--bar-text);
	}

	.user > .btn:hover {
		background: var(--bar-hover);
	}

	/* The currency switch: two segments, the active one filled; big enough
	   to tap, plain buttons for the keyboard. */
	/* The right-hand side: currency switch, add, bell and the avatar. */
	.tools {
		display: flex;
		align-items: center;
		gap: 4px;
		margin-left: auto;
	}

	.switch {
		display: inline-flex;
		margin-right: 4px;
		padding: 3px;
		border: 1px solid light-dark(transparent, var(--border));
		border-radius: 999px;
		background: light-dark(color-mix(in srgb, var(--on-accent) 16%, transparent), color-mix(in srgb, var(--accent) 8%, var(--surface)));
	}

	.switch button {
		min-width: 46px;
		height: 32px;
		padding: 0 10px;
		border: 0;
		border-radius: 999px;
		background: none;
		color: var(--bar-muted);
		font: inherit;
		font-size: 0.8rem;
		font-weight: 650;
		letter-spacing: 0.02em;
		cursor: pointer;
	}

	/* Not the shared .switch's hover: this one sits on the bar. */
	.switch button:hover {
		background: none;
		color: var(--bar-text);
	}

	.switch button[aria-pressed='true'] {
		background: light-dark(var(--on-accent), var(--accent));
		color: light-dark(var(--accent), var(--on-accent));
	}

	.switch button:focus-visible {
		outline: 2px solid var(--bar-active);
		outline-offset: 1px;
	}


	.round {
		position: relative;
		display: grid;
		place-items: center;
		width: 40px;
		height: 40px;
		border-radius: 50%;
		color: var(--bar-muted);
	}

	.round:hover,
	.round.active {
		background: var(--bar-hover);
		color: var(--bar-text);
	}

	.round svg {
		fill: none;
		stroke: currentColor;
		stroke-width: 1.8;
		stroke-linecap: round;
		stroke-linejoin: round;
	}

	.badge {
		position: absolute;
		top: 3px;
		right: 2px;
		min-width: 18px;
		height: 18px;
		padding: 0 5px;
		border-radius: 9px;
		background: light-dark(var(--on-accent), var(--accent));
		color: light-dark(var(--accent), var(--on-accent));
		font-size: 0.7rem;
		font-weight: 700;
		line-height: 18px;
		text-align: center;
		box-shadow: 0 0 0 2px var(--bar-bg);
	}

	.user {
		position: relative;
	}

	/* The avatar button's name stays on one line next to the switch. */
	.name {
		white-space: nowrap;
	}

	/* A card of its own: the page's colors, not the bar's. */
	.menu {
		color: var(--text);
		position: absolute;
		right: 0;
		top: calc(100% + 6px);
		min-width: 200px;
		padding: 6px;
		display: grid;
		gap: 2px;
	}

	/* Full-width rows, highlighted under the pointer or keyboard focus. */
	.menu .btn {
		justify-content: flex-start;
		width: 100%;
		padding: 0 12px;
	}

	.menu .btn:hover,
	.menu .btn:focus-visible {
		background: var(--surface-2);
		color: var(--text);
		outline: none;
	}

	.page {
		max-width: 960px;
		margin: 0 auto;
		padding: 24px var(--space) 96px;
	}

	.auth {
		min-height: 100dvh;
		display: grid;
		grid-template-rows: 1fr auto;
		place-items: center;
		padding: var(--space);
	}

	.page.open {
		padding-bottom: 32px;
	}

	.foot {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 4px 8px;
		margin-top: 40px;
		padding-top: 16px;
		border-top: 1px solid var(--border);
	}

	.auth .foot {
		margin-top: 24px;
		border-top: 0;
	}

	.tabs {
		display: none;
	}

	@media (max-width: 720px) {
		/* On phones the bell is the bottom bar's last tab; + takes its place. */
		.desktop,
		.name,
		.bell {
			display: none;
		}

		.switch button {
			min-width: 40px;
			padding: 0 8px;
			font-size: 0.75rem;
		}

		.page {
			padding-top: 16px;
		}

		.tabs {
			display: grid;
			/* Five equal columns; labels shrink on narrow phones so the longest
			   (Obaveštenja) still fits in one. */
			grid-template-columns: repeat(5, minmax(0, 1fr));
			align-items: end;
			position: fixed;
			bottom: 0;
			left: 0;
			right: 0;
			z-index: 10;
			background: var(--surface);
			border-top: 1px solid var(--border);
			padding-bottom: env(safe-area-inset-bottom);
		}

		.tabs a {
			display: grid;
			justify-items: center;
			gap: 2px;
			min-height: 56px;
			padding: 6px 0 6px;
			font-size: min(0.68rem, 2.6vw);
			white-space: nowrap;
			color: var(--muted);
			font-weight: 550;
		}

		.tabs .icon {
			display: grid;
			place-items: center;
			width: 52px;
			height: 30px;
			border-radius: 15px;
			transition: background 0.15s;
		}

		.tabs svg {
			fill: none;
			stroke: currentColor;
			stroke-width: 1.8;
			stroke-linecap: round;
			stroke-linejoin: round;
		}

		.tabs a.active {
			color: var(--accent);
		}

		.tabs a.active .icon {
			background: var(--accent-soft);
		}

		.tabs a.active svg {
			stroke-width: 2.2;
		}

		.tabs a:hover {
			text-decoration: none;
		}

		.tabs .icon {
			position: relative;
		}

		/* Unread notifications on the inbox tab's bell. */
		.tabs .badge {
			top: -2px;
			right: 8px;
			background: var(--accent);
			color: var(--on-accent);
			box-shadow: 0 0 0 2px var(--surface);
		}

		/* Skeniraj: a round accent button raised out of the bar, its label
		   in the accent. */
		.tabs a.main {
			color: var(--accent);
			font-weight: 650;
		}

		.tabs a.main .icon,
		.tabs a.main.active .icon {
			width: 58px;
			height: 58px;
			margin-top: -28px;
			border-radius: 50%;
			background: var(--accent);
			color: var(--on-accent);
		}

		.tabs a.main svg {
			width: 28px;
			height: 28px;
			stroke-width: 2;
		}

		.tabs a.main:active .icon {
			transform: scale(0.96);
		}
	}
</style>
