<script lang="ts">
	// Catches the browser's one-time install offer for Podešavanja.
	import '#lib/install.svelte.ts';
	import '@fontsource-variable/ibm-plex-sans/wght.css';
	import '@fontsource/ibm-plex-mono/400.css';
	import '@fontsource/ibm-plex-mono/600.css';
	import '@fontsource/ibm-plex-mono/700.css';
	import '../app.css';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page, updated } from '$app/state';
	import { untrack } from 'svelte';
	import { loadCategories, resetCategories } from '#lib/categories.svelte.ts';
	import { initials } from '#lib/format.ts';
	import { emailGated, gateRedirect } from '#lib/email.ts';
	import { farewell } from '#lib/account.ts';
	import { loadHousehold, loadMe, session, signOut } from '#lib/session.svelte.ts';
	import { apply, loadSettings } from '#lib/settings.svelte.ts';
	import { clearPhotos } from '#lib/avatars.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
	import UpdateNotice from '#lib/components/UpdateNotice.svelte';
	import { checkUpdated, prefetchUpdate } from '#lib/update.svelte.ts';
	import { loadProfile, profile, setProfile } from '#lib/profile.svelte.ts';
	import { loadRates, resetRates } from '#lib/rates.svelte.ts';
	import { inbox, refreshUnread } from '#lib/inbox.svelte.ts';
	import { showSecondary, view } from '#lib/view.svelte.ts';
	import { setLucideProps } from '@lucide/svelte/context';
	import Bell from '@lucide/svelte/icons/bell';
	import ChartColumn from '@lucide/svelte/icons/chart-column';
	import LayoutGrid from '@lucide/svelte/icons/layout-grid';
	import Plus from '@lucide/svelte/icons/plus';
	import Receipt from '@lucide/svelte/icons/receipt';
	import ScanQrCode from '@lucide/svelte/icons/scan-qr-code';

	let { children } = $props();

	// Sign-in pages, for the signed out only; open pages, for everyone; the
	// pages of links from mail, for everyone and shown like the sign-in pages.
	const publicPaths = ['/login', '/register', '/forgot-password'];
	const openPaths = ['/about', '/privacy', '/whats-new'];
	const mailPaths = ['/verify-email', '/confirm-email', '/reset-password'];
	const isPublic = $derived(publicPaths.includes(page.url.pathname));
	const isOpen = $derived(openPaths.includes(page.url.pathname));
	const isMail = $derived(mailPaths.includes(page.url.pathname));
	// An unconfirmed address blocks the app (when the server sends email).
	const gated = $derived(session.signedIn && emailGated(session.me));

	// Signed out: only the sign-in pages. Signed in: not those.
	$effect(() => {
		if (!session.signedIn && !isPublic && !isOpen && !isMail) {
			// The account was just deleted: the app is already on its way.
			if (farewell.leaving) return;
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

	// A new release: fetch it in the background, and load the next page in
	// full so it arrives between pages, never in the middle of a form.
	checkUpdated();
	$effect(() => {
		if (updated.current) prefetchUpdate();
	});
	beforeNavigate(({ willUnload, to }) => {
		if (updated.current && !willUnload && to?.url) location.href = to.url.href;
	});

	// The cookie's settings were applied before paint (app.html); this also
	// sets the toolbar color.
	apply();

	// Icons everywhere are Lucide's (lucide.dev), drawn a little lighter
	// than its default.
	setLucideProps({ strokeWidth: 1.8 });

	const tabs = [
		{ href: '/home', label: 'Početna', icon: LayoutGrid },
		// Stavke (/items) and Kategorije (/categories) are its other views.
		{ href: '/expenses', also: ['/items', '/categories'], label: 'Troškovi', icon: Receipt },
		{ href: '/scan', label: 'Skeniraj', icon: ScanQrCode },
		{ href: '/stats', label: 'Statistika', icon: ChartColumn }
	];

	// The phone's bottom bar: the tabs with Skeniraj in the middle as a
	// raised round button, and the inbox (the header's bell on desktop) last.
	const phoneTabs = $derived([
		...tabs.map((t) => ({ ...t, main: t.href === '/scan', inbox: false })),
		{ href: '/inbox', label: 'Obaveštenja', icon: Bell, main: false, inbox: true }
	]);

	const under = (href: string) => page.url.pathname === href || page.url.pathname.startsWith(href + '/');
	const active = (t: { href: string; also?: string[] }) => under(t.href) || !!t.also?.some(under);
	let menuOpen = $state(false);

	// Installed on iOS, block pinch zoom where the viewport tag and
	// touch-action don't (see app.html).
	$effect(() => {
		if (!matchMedia('(display-mode: standalone)').matches) return;
		const block = (e: Event) => e.preventDefault();
		document.addEventListener('gesturestart', block);
		return () => document.removeEventListener('gesturestart', block);
	});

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
<div class="shell">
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
				<Plus size={22} aria-hidden="true" />
			</a>
			<a class="round bell" href="/inbox" class:active={under('/inbox')} aria-label={inbox.unread ? `Obaveštenja: ${inbox.unread} nepročitano` : 'Obaveštenja'}>
				<Bell size={22} aria-hidden="true" />
				{#if inbox.unread}<span class="badge">{inbox.unread > 9 ? '9+' : inbox.unread}</span>{/if}
			</a>
			<div class="user" bind:this={userMenu}>
				<button class="btn ghost small" onclick={() => (menuOpen = !menuOpen)} aria-expanded={menuOpen} aria-haspopup="menu" aria-label="Korisnički meni">
					<Avatar userID={session.userID} version={profile.data?.photo_version} name={session.name} />
					<span class="name">{session.name}</span>
				</button>
				{#if menuOpen}
					<div class="menu card" role="menu">
						<a class="btn ghost small" role="menuitem" href="/obligations" onclick={() => (menuOpen = false)}>Obaveze</a>
						<a class="btn ghost small" role="menuitem" href="/household" onclick={() => (menuOpen = false)}>Domaćinstvo</a>
						<a class="btn ghost small" role="menuitem" href="/files" onclick={() => (menuOpen = false)}>Datoteke</a>
						<a class="btn ghost small" role="menuitem" href="/settings" onclick={() => (menuOpen = false)}>Podešavanja</a>
						<a class="btn ghost small" role="menuitem" href="/about" onclick={() => (menuOpen = false)}>O aplikaciji</a>
						<a class="btn ghost small" role="menuitem" href="/privacy" onclick={() => (menuOpen = false)}>Privatnost</a>
						<button class="btn ghost small" role="menuitem" onclick={() => { menuOpen = false; signOut(); }}>Odjavi se</button>
					</div>
				{/if}
			</div>
			</div>
		</div>
	</header>

	<main class="page">
		<UpdateNotice />
		{@render children()}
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
					<t.icon size={t.main ? 28 : 24} strokeWidth={t.main ? 2 : undefined} />
					{#if t.inbox && inbox.unread}<span class="badge">{inbox.unread > 9 ? '9+' : inbox.unread}</span>{/if}
				</span>
				<span>{t.label}</span>
			</a>
		{/each}
	</nav>
</div>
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
		<UpdateNotice />
		{@render children()}
		{@render footer()}
	</main>
{/if}

<ConfirmDialog />

<!-- Signed in, "O aplikaciji" and "Privatnost" are in the user menu; elsewhere these links. -->
{#snippet footer()}
	<footer class="foot small">
		{#if page.url.pathname !== '/about'}<a href="/about">O aplikaciji</a>{/if}
		{#if page.url.pathname !== '/privacy'}<a href="/privacy">Privatnost</a>{/if}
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

	/* A column at least as tall as the screen: the page grows to fill it, so
	   on a short page the phone's tab bar still ends up at the bottom. */
	.shell {
		display: flex;
		flex-direction: column;
		min-height: 100vh;
		min-height: 100dvh;
	}

	.shell > .page {
		flex: 1;
		width: 100%;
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

		.shell > .page {
			padding-bottom: 32px;
		}

		.tabs {
			display: grid;
			/* Five equal columns; labels shrink on narrow phones so the longest
			   (Obaveštenja) still fits in one. */
			grid-template-columns: repeat(5, minmax(0, 1fr));
			align-items: end;
			/* Sticky at the end of the full-height column rather than fixed:
			   iOS doesn't always pin a fixed bar to the bottom of the screen. */
			position: sticky;
			bottom: 0;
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


		.tabs a.active {
			color: var(--accent);
		}

		.tabs a.active .icon {
			background: var(--accent-soft);
		}

		.tabs a.active :global(svg) {
			stroke-width: 2.2;
		}

		.tabs a.main :global(svg) {
			stroke-width: 2;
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


		.tabs a.main:active .icon {
			transform: scale(0.96);
		}
	}
</style>
