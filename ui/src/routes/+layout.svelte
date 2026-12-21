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
	import { appLink, canInvoke, forgetServer, isDesktopClient, onComputer, updateTray } from '#lib/desktop.ts';
	import { get } from '#lib/api.ts';
	import type { SessionInfo } from '#lib/types.ts';
	import { initials } from '#lib/format.ts';
	import { emailGated, gateRedirect } from '#lib/email.ts';
	import { farewell } from '#lib/account.ts';
	import { loadHousehold, loadMe, session, signOut } from '#lib/session.svelte.ts';
	import { apply, loadSettings, settings, update } from '#lib/settings.svelte.ts';
	import { clearPhotos } from '#lib/avatars.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
	import UpdateNotice from '#lib/components/UpdateNotice.svelte';
	import { appVersion, checkUpdated, prefetchUpdate } from '#lib/update.svelte.ts';
	import { loadProfile, profile, setProfile } from '#lib/profile.svelte.ts';
	import { loadRates, resetRates } from '#lib/rates.svelte.ts';
	import { inbox, refreshUnread } from '#lib/inbox.svelte.ts';
	import { desktopNotifications, setDesktopNotifications, startDesktopNotifications } from '#lib/desktopNotify.svelte.ts';
	import { showSecondary, view } from '#lib/view.svelte.ts';
	import { setLucideProps } from '@lucide/svelte/context';
	import Bell from '@lucide/svelte/icons/bell';
	import CalendarClock from '@lucide/svelte/icons/calendar-clock';
	import ChartColumn from '@lucide/svelte/icons/chart-column';
	import EllipsisVertical from '@lucide/svelte/icons/ellipsis-vertical';
	import Folder from '@lucide/svelte/icons/folder';
	import LayoutGrid from '@lucide/svelte/icons/layout-grid';
	import Plus from '@lucide/svelte/icons/plus';
	import Receipt from '@lucide/svelte/icons/receipt';
	import ScanQrCode from '@lucide/svelte/icons/scan-qr-code';
	import PanelLeftClose from '@lucide/svelte/icons/panel-left-close';
	import PanelLeftOpen from '@lucide/svelte/icons/panel-left-open';
	import Settings from '@lucide/svelte/icons/settings';
	import SearchField from '#lib/components/SearchField.svelte';
	import Users from '@lucide/svelte/icons/users';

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

	// The desktop app: system notifications for what arrives in the inbox
	// while it's open (it has no push), and a clicked one opening its page
	// without a reload.
	$effect(() => {
		const userId = session.me?.id;
		if (!session.signedIn || gated || !userId) return;

		return untrack(() => startDesktopNotifications(userId));
	});
	$effect(() => {
		const w = window as unknown as { __sitnisOpen?: (path: string) => void };
		w.__sitnisOpen = (path) => {
			if (path.startsWith('/') && !path.startsWith('//')) goto(path);
		};
		return () => delete w.__sitnisOpen;
	});
	// The tray's menu: the unread count and the notification switch, which
	// it can also flip.
	$effect(() => {
		if (!desktopNotifications.tray) return;
		updateTray(session.signedIn ? inbox.unread : 0, desktopNotifications.supported ? desktopNotifications.enabled : null);
	});
	$effect(() => {
		const w = window as unknown as { __sitnisSetNotifications?: (on: boolean) => void };
		w.__sitnisSetNotifications = (on) => setDesktopNotifications(on === true);
		return () => delete w.__sitnisSetNotifications;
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

	// The other pages: under the tabs in the menu on the left, and in the
	// top bar's "more" menu on a phone. Podešavanja last, at the bottom of
	// the column.
	const pages = [
		{ href: '/obligations', label: 'Obaveze', icon: CalendarClock },
		{ href: '/household', label: 'Domaćinstvo', icon: Users },
		{ href: '/files', label: 'Datoteke', icon: Folder }
	];
	const settingsPage = { href: '/settings', label: 'Podešavanja', icon: Settings };

	// The phone's bottom bar: the tabs with Skeniraj in the middle as a
	// raised round button, and the inbox (the header's bell on desktop) last.
	const phoneTabs = $derived([
		...tabs.map((t) => ({ ...t, main: t.href === '/scan', inbox: false })),
		{ href: '/inbox', label: 'Obaveštenja', icon: Bell, main: false, inbox: true }
	]);

	const under = (href: string) => page.url.pathname === href || page.url.pathname.startsWith(href + '/');
	const active = (t: { href: string; also?: string[] }) => under(t.href) || !!t.also?.some(under);
	let menuOpen = $state(false);
	let moreOpen = $state(false);

	// In the desktop app (desktop/), the avatar menu can go back to its
	// connect screen to pick another server; older apps can't.
	const desktopMenu = canInvoke();

	// In a computer's browser, "Otvori u aplikaciji" hands the page over to
	// the desktop app (a sitnis:// link), for those who use it: one of their
	// sessions is the app. Asked when the menu first opens.
	let usesApp = $state(false);
	let askedApp = false;
	$effect(() => {
		if (!menuOpen || askedApp || !onComputer) return;
		askedApp = true;
		get<SessionInfo[]>('/auth/sessions')
			.then(({ data }) => (usesApp = data.some((s) => isDesktopClient(s.client))))
			.catch(() => {});
	});

	// Installed on iOS, block pinch zoom where the viewport tag and
	// touch-action don't (see app.html).
	$effect(() => {
		if (!matchMedia('(display-mode: standalone)').matches) return;
		const block = (e: Event) => e.preventDefault();
		document.addEventListener('gesturestart', block);
		return () => document.removeEventListener('gesturestart', block);
	});

	let userMenu = $state<HTMLElement>();
	let moreMenu = $state<HTMLElement>();

	// The top bar's height: the menu on the left (on a computer) sticks
	// right under it.
	let topHeight = $state(61);

	// The avatar and "more" menus close on a click or tap anywhere outside
	// them, on Escape, and when a page opens.
	function outside(e: PointerEvent) {
		if (menuOpen && userMenu && !userMenu.contains(e.target as Node)) menuOpen = false;
		if (moreOpen && moreMenu && !moreMenu.contains(e.target as Node)) moreOpen = false;
	}

	function escape(e: KeyboardEvent) {
		if (e.key !== 'Escape') return;
		menuOpen = false;
		moreOpen = false;
	}

	// The menu on the left, wide (with names) or narrow (icons only), per
	// device like the other interface settings. Ctrl+B (⌘B on a Mac)
	// toggles it, on a computer: phones have the bottom bar.
	const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);
	const collapseKey = mac ? '⌘B' : 'Ctrl+B';
	const collapseLabel = $derived(settings.menu_icons ? 'Proširi meni' : 'Skupi meni');

	function toggleMenu() {
		update({ menu_icons: !settings.menu_icons });
	}

	function menuKey(e: KeyboardEvent) {
		if (!(mac ? e.metaKey : e.ctrlKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== 'b') return;
		if (!matchMedia('(min-width: 721px)').matches) return;
		e.preventDefault();
		toggleMenu();
	}

	$effect(() => {
		page.url.pathname;
		menuOpen = false;
		moreOpen = false;
	});
</script>

<svelte:window
	onpointerdown={outside}
	onkeydown={(e) => {
		escape(e);
		menuKey(e);
	}}
/>

<!-- See .remove-blur in app.css: keeps iOS from blurring the top of the
     installed app. Draws nothing. -->
<div class="remove-blur" aria-hidden="true"></div>

{#if session.signedIn && !isPublic && !isMail && !gated}
<div class="shell" style:--top-h={`${topHeight}px`}>
	<header class="top" bind:clientHeight={topHeight}>
		<div class="inner">
			<a class="brand" href="/home" aria-label="Sitniš"><img class="logo" src="/favicon.svg" alt="" width="28" height="28" /> <span class="brand-name">Sitniš<span class="version">{appVersion ? `v${appVersion}` : 'razvojna verzija'}</span></span></a>
			<div class="find">
				<SearchField />
			</div>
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
				<span class="add-label" aria-hidden="true">Dodaj</span>
			</a>
			<a class="round bell" href="/inbox" class:active={under('/inbox')} aria-label={inbox.unread ? `Obaveštenja: ${inbox.unread} nepročitano` : 'Obaveštenja'}>
				<Bell size={22} aria-hidden="true" />
				{#if inbox.unread}<span class="badge">{inbox.unread > 9 ? '9+' : inbox.unread}</span>{/if}
			</a>
			<!-- On a phone, the pages that aren't in the bottom bar. -->
			<div class="more" bind:this={moreMenu}>
				<button
					type="button"
					class="round"
					class:active={moreOpen || [...pages, settingsPage].some(active)}
					onclick={() => (moreOpen = !moreOpen)}
					aria-expanded={moreOpen}
					aria-haspopup="menu"
					aria-label="Još"
					title="Još"
				>
					<EllipsisVertical size={22} aria-hidden="true" />
				</button>
				{#if moreOpen}
					<div class="menu card" role="menu">
						{#each [...pages, settingsPage] as p (p.href)}
							<a class="btn ghost small" class:current={active(p)} role="menuitem" href={p.href} onclick={() => (moreOpen = false)}>
								<p.icon size={18} aria-hidden="true" />
								{p.label}
							</a>
						{/each}
					</div>
				{/if}
			</div>
			<div class="user" bind:this={userMenu}>
				<button class="btn ghost small" onclick={() => (menuOpen = !menuOpen)} aria-expanded={menuOpen} aria-haspopup="menu" aria-label="Korisnički meni">
					<Avatar userID={session.userID} version={profile.data?.photo_version} name={session.name} />
					<span class="name">{session.name}</span>
				</button>
				{#if menuOpen}
					<div class="menu card" role="menu">
						<a class="btn ghost small" role="menuitem" href="/about" onclick={() => (menuOpen = false)}>O aplikaciji</a>
						<a class="btn ghost small" role="menuitem" href="/privacy" onclick={() => (menuOpen = false)}>Privatnost</a>
						{#if usesApp}
							<a class="btn ghost small" role="menuitem" href={appLink(page.url)} onclick={() => (menuOpen = false)}>Otvori u aplikaciji</a>
						{/if}
						{#if desktopMenu}
							<button class="btn ghost small" role="menuitem" onclick={() => { menuOpen = false; forgetServer(); }}>Promeni server</button>
						{/if}
						<button class="btn ghost small" role="menuitem" onclick={() => { menuOpen = false; signOut(); }}>Odjavi se</button>
					</div>
				{/if}
			</div>
			</div>
		</div>
	</header>

	<!-- On a computer, the menu in a column on the left: with labels, or
	     icons only (html data-menu, Podešavanja → Izgled). Phones have the
	     bottom bar instead. -->
	<nav class="side" aria-label="Glavni meni">
		{#each tabs as t (t.href)}
			{@render sideLink(t)}
		{/each}
		{#each pages as p (p.href)}
			{@render sideLink(p)}
		{/each}
		<div class="pinned">
			{@render sideLink(settingsPage)}
			<button
				type="button"
				class="collapse"
				onclick={toggleMenu}
				aria-expanded={!settings.menu_icons}
				aria-label={collapseLabel}
				title="{collapseLabel} ({collapseKey})"
			>
				{#if settings.menu_icons}
					<PanelLeftOpen size={22} aria-hidden="true" />
				{:else}
					<PanelLeftClose size={22} aria-hidden="true" />
				{/if}
				<span class="label">{collapseLabel}</span>
			</button>
		</div>
	</nav>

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

{#snippet sideLink(t: { href: string; also?: string[]; label: string; icon: typeof Settings })}
	<a href={t.href} class:active={active(t)} title={settings.menu_icons ? t.label : undefined} aria-current={active(t) ? 'page' : undefined}>
		<t.icon size={22} aria-hidden="true" />
		<span class="label">{t.label}</span>
	</a>
{/snippet}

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
		max-width: var(--page-w);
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

	/* The name, and under it the version, small, as a breadcrumb. */
	.brand-name {
		display: grid;
		line-height: 1.1;
	}

	.version {
		color: var(--bar-muted);
		font-size: 0.7rem;
		font-weight: 500;
		letter-spacing: 0.02em;
		white-space: nowrap;
	}

	.logo {
		display: block;
		width: 28px;
		height: 28px;
		border-radius: 6px;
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

	/* The search field, in the middle of the bar on a computer. */
	.find {
		display: flex;
		flex: 1 1 auto;
		min-width: 0;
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


	/* Links and the "more" button alike: no browser button border. */
	.round {
		position: relative;
		display: grid;
		place-items: center;
		width: 40px;
		height: 40px;
		padding: 0;
		border: 0;
		border-radius: 50%;
		background: none;
		color: var(--bar-muted);
		cursor: pointer;
	}

	.round:focus-visible {
		outline: 2px solid var(--bar-active);
		outline-offset: 1px;
	}

	.round:hover,
	.round.active {
		background: var(--bar-hover);
		color: var(--bar-text);
	}

	/* Dodaj is written out on a computer; a phone shows the plus alone. */
	.add-label {
		display: none;
	}

	@media (min-width: 721px) {
		/* A filled pill in the colours of the switch's chosen currency. */
		.round.add {
			display: flex;
			gap: 6px;
			width: auto;
			height: 36px;
			padding: 0 14px 0 10px;
			border-radius: 999px;
			background: light-dark(var(--on-accent), var(--accent));
			color: light-dark(var(--accent), var(--on-accent));
			font-size: 0.9rem;
			font-weight: 650;
			text-decoration: none;
		}

		.round.add:hover,
		.round.add.active {
			background: light-dark(color-mix(in srgb, var(--on-accent) 88%, var(--accent)), color-mix(in srgb, var(--accent) 85%, var(--on-accent)));
			color: light-dark(var(--accent), var(--on-accent));
		}

		.round.add :global(svg) {
			width: 18px;
			height: 18px;
		}

		/* Centred by its letters, not by the font's line box, which has
		   more room above the letters than below. */
		.add-label {
			display: inline;
			line-height: 1;
			text-box: trim-both cap alphabetic;
		}

		/* Room between the switch, Dodaj, the bell and the account. */
		.tools {
			gap: 14px;
		}

		.switch {
			margin-right: 0;
		}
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

	.user,
	.more {
		position: relative;
	}

	/* "More" is for phones; a computer has the menu on the left. */
	.more {
		display: none;
	}

	.more .menu {
		min-width: 220px;
	}

	.more .menu .btn {
		gap: 12px;
	}

	.more .menu .btn.current {
		color: var(--accent);
	}

	/* The avatar button's name stays on one line next to the switch. */
	.name {
		white-space: nowrap;
	}

	/* Below 1000px the avatar stands alone, leaving the search room. */
	@media (max-width: 999px) {
		.name {
			display: none;
		}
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
		max-width: var(--page-w);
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

	.tabs,
	.side {
		display: none;
	}

	/*
	 * On a computer the top bar spans the screen with the logo and the
	 * tools, and the menu goes down a column on the left under it: with
	 * labels, or icons only (html data-menu="icons"; the labels stay for
	 * screen readers and tooltips). Phones have the bottom bar instead.
	 */
	@media (min-width: 721px) {
		.shell {
			display: grid;
			grid-template-columns: var(--side-w, 224px) minmax(0, 1fr);
			grid-template-rows: auto 1fr;
		}

		:global(html[data-menu='icons']) .shell {
			--side-w: 76px;
		}

		.shell > .top {
			grid-column: 1 / -1;
		}

		/* The logo over the column, the tools at the far right, and the
		   search in the middle of the window: the two sides share what's
		   left equally, whatever their widths. */
		.shell > .top .inner {
			display: grid;
			grid-template-columns: 1fr minmax(0, 520px) 1fr;
			max-width: none;
		}

		.shell > .top .brand {
			justify-self: start;
		}

		.shell > .top .tools {
			justify-self: end;
			margin-left: 0;
		}

		/* The page is centred on the window, not on the space right of the
		   menu: moved left by the menu's width, as far as the menu allows.
		   cqw is the shell's width, which leaves out the scrollbar. */
		.shell {
			container-type: inline-size;
		}

		.shell > .page {
			margin-left: max(0px, calc((100cqw - var(--page-w)) / 2 - var(--side-w, 224px)));
			margin-right: auto;
		}

		.side {
			display: flex;
			flex-direction: column;
			gap: 4px;
			position: sticky;
			top: var(--top-h);
			align-self: start;
			height: calc(100dvh - var(--top-h));
			overflow-y: auto;
			padding: 16px 12px;
			border-right: 1px solid var(--border);
			background: var(--surface);
		}

		.side a,
		.side .collapse {
			display: flex;
			align-items: center;
			gap: 12px;
			min-height: 44px;
			padding: 0 12px;
			border-radius: var(--radius-sm);
			color: var(--muted);
			font-weight: 550;
			white-space: nowrap;
		}

		.side a:hover,
		.side .collapse:hover {
			background: var(--surface-2);
			color: var(--text);
			text-decoration: none;
		}

		.side a.active {
			background: var(--accent-soft);
			color: var(--accent);
		}

		.side a.active :global(svg) {
			stroke-width: 2.2;
		}

		.side a:focus-visible,
		.side .collapse:focus-visible {
			outline: 2px solid var(--accent);
			outline-offset: -2px;
		}

		.side :global(svg) {
			flex: none;
		}

		/* Podešavanja and the collapse button at the bottom of the column. */
		.side .pinned {
			display: grid;
			gap: 4px;
			margin-top: auto;
			padding-top: 8px;
		}

		.side .collapse {
			width: 100%;
			border: 0;
			background: none;
			font: inherit;
			text-align: left;
			cursor: pointer;
		}

		:global(html[data-menu='icons']) .side a,
		:global(html[data-menu='icons']) .side .collapse {
			justify-content: center;
			min-height: 48px;
			padding: 0;
		}

		:global(html[data-menu='icons']) .side .label {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
			white-space: nowrap;
		}
	}

	@media (max-width: 720px) {
		/* On phones the bell is the bottom bar's last tab; + takes its place. */
		.name,
		.bell {
			display: none;
		}

		.more {
			display: block;
		}

		/* No room for search on a phone. */
		.find {
			display: none;
		}

		/* Room between the switch, +, more and the avatar for thumbs. */
		.tools {
			gap: 12px;
		}

		/* The version shortens rather than pushing the tools off a narrow
		   phone; on a computer the logo keeps its width, so the search
		   never runs into it. */
		.brand,
		.brand-name {
			min-width: 0;
		}

		.version {
			overflow: hidden;
			text-overflow: ellipsis;
		}

		/* What makes that room on a narrow screen. */
		.inner {
			gap: 12px;
		}

		.switch {
			margin-right: 0;
		}

		.user > .btn {
			padding: 0 4px;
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

	/* The smallest phones: the coin alone, so the tools still fit. */
	@media (max-width: 359px) {
		.brand-name {
			display: none;
		}
	}
</style>
