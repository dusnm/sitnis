<script lang="ts">
	import AppSection from '#lib/settings/AppSection.svelte';
	import AppearanceSection from '#lib/settings/AppearanceSection.svelte';
	import DeleteAccountSection from '#lib/settings/DeleteAccountSection.svelte';
	import InvitesSection from '#lib/settings/InvitesSection.svelte';
	import NotificationsSection from '#lib/settings/NotificationsSection.svelte';
	import ProfileSection from '#lib/settings/ProfileSection.svelte';
	import ReportsSection from '#lib/settings/ReportsSection.svelte';
	import SecuritySection from '#lib/settings/SecuritySection.svelte';
	import SessionsSection from '#lib/settings/SessionsSection.svelte';
	import { replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import { emailGated } from '#lib/email.ts';
	import { session } from '#lib/session.svelte.ts';

	const all = [
		{ id: 'profil', label: 'Profil' },
		{ id: 'izgled', label: 'Izgled' },
		{ id: 'izvestaji', label: 'Izveštaji' },
		{ id: 'obavestenja', label: 'Obaveštenja' },
		{ id: 'bezbednost', label: 'Bezbednost' },
		{ id: 'pozivnice', label: 'Pozivnice' },
		{ id: 'sesije', label: 'Sesije' },
		{ id: 'aplikacija', label: 'Aplikacija' },
		{ id: 'brisanje', label: 'Brisanje naloga' }
	];

	// Until the address is confirmed, the server allows only these.
	const whileGated = ['profil', 'izgled', 'sesije', 'aplikacija'];
	const gated = $derived(emailGated(session.me));
	const sections = $derived(gated ? all.filter((s) => whileGated.includes(s.id)) : all);
	const shown = (id: string) => sections.some((s) => s.id === id);

	// The section being read: the last one whose top has passed a line just
	// below the sticky header. Over the page's last screenful that line moves
	// down to the bottom of the screen, so sections too close to the end to
	// reach the header (Sesije) still take their turn before the last one.
	// A section picked from the links stays current until the reader
	// scrolls by hand. Its link is highlighted, and on phones scrolled into
	// view in the row of chips when it isn't already.
	let current = $state(all[0].id);
	let picked: string | undefined;
	let nav = $state<HTMLElement>();

	$effect(() => {
		let frame = 0;
		const update = () => {
			frame = 0;
			// Below the sticky header (and on phones the row of chips).
			if (picked) {
				current = picked;
				return;
			}
			const offset = window.innerWidth <= 720 ? 124 : 96;
			const span = window.innerHeight - offset;
			const left = document.documentElement.scrollHeight - window.innerHeight - window.scrollY;
			const line = offset + (span - 24) * Math.max(0, 1 - Math.max(0, left) / span);
			let id = sections[0].id;
			for (const s of sections) {
				const el = document.getElementById(s.id);
				if (el && el.getBoundingClientRect().top <= line) id = s.id;
			}
			current = id;
		};
		const onScroll = () => (frame ||= requestAnimationFrame(update));
		// The reader scrolling by hand ends a pick from the links.
		const byHand = () => {
			if (!picked) return;
			picked = undefined;
			onScroll();
		};
		const keys = (e: KeyboardEvent) => {
			if (['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End', ' '].includes(e.key)) byHand();
		};

		update();
		window.addEventListener('scroll', onScroll, { passive: true });
		window.addEventListener('resize', onScroll);
		window.addEventListener('wheel', byHand, { passive: true });
		window.addEventListener('touchmove', byHand, { passive: true });
		window.addEventListener('keydown', keys);

		return () => {
			window.removeEventListener('scroll', onScroll);
			window.removeEventListener('resize', onScroll);
			window.removeEventListener('wheel', byHand);
			window.removeEventListener('touchmove', byHand);
			window.removeEventListener('keydown', keys);
			cancelAnimationFrame(frame);
		};
	});

	// On phones the links are a scrolling row: bring the current one into
	// it, but leave the row alone while the link is in view (a tapped one
	// always is), so it never scrolls at the same time as the page.
	$effect(() => {
		const link = nav?.querySelector<HTMLElement>(`a[href="#${current}"]`);
		if (!nav || !link || nav.scrollWidth <= nav.clientWidth) return;
		const left = link.offsetLeft - nav.scrollLeft;
		if (left >= 0 && left + link.offsetWidth <= nav.clientWidth) return;
		nav.scrollTo({ left: link.offsetLeft - (nav.clientWidth - link.offsetWidth) / 2, behavior: 'smooth' });
	});

	// A link goes to its section without a browser jump to the #hash: one
	// scroll of the page, the address updated in place (no history entry
	// to step back through), and the section current right away.
	function go(e: MouseEvent, id: string) {
		const section = document.getElementById(id);
		if (!section || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		e.preventDefault();
		picked = current = id;
		section.scrollIntoView({ block: 'start' });
		replaceState(`#${id}`, page.state);
	}
</script>

<svelte:head><title>Podešavanja · Sitniš</title></svelte:head>

<h1>Podešavanja</h1>

{#if gated}
	<div class="notice">Ostala podešavanja su dostupna kada <a href="/verify-email">potvrdite adresu e-pošte</a>.</div>
{/if}

<div class="layout">
	<nav class="sections" aria-label="Odeljci podešavanja" bind:this={nav}>
		{#each sections as s (s.id)}
			<a href={`#${s.id}`} onclick={(e) => go(e, s.id)} class:current={current === s.id} aria-current={current === s.id ? 'location' : undefined}>{s.label}</a>
		{/each}
	</nav>

	<div class="stack content">
		<ProfileSection />
		<AppearanceSection />
		{#if shown('izvestaji')}<ReportsSection />{/if}
		{#if shown('obavestenja')}<NotificationsSection />{/if}
		{#if shown('bezbednost')}<SecuritySection />{/if}
		{#if shown('pozivnice')}<InvitesSection />{/if}
		<SessionsSection />
		<AppSection />
		{#if shown('brisanje')}<DeleteAccountSection />{/if}
	</div>
</div>

<style>
	.layout {
		display: grid;
		grid-template-columns: 160px 1fr;
		gap: 24px;
		align-items: start;
	}

	.sections {
		position: sticky;
		top: 80px;
		display: grid;
		gap: 2px;
	}

	.sections a {
		padding: 8px 12px;
		border-radius: var(--radius-sm);
		color: var(--muted);
		font-weight: 550;
	}

	.sections a:hover {
		background: var(--surface-2);
		color: var(--text);
		text-decoration: none;
	}

	/* The section being read, in the accent bar's colors (app.css --bar-*). */
	.sections a.current {
		background: var(--bar-bg);
		color: var(--bar-active);
	}

	.content {
		min-width: 0;
	}

	.content :global(section) {
		scroll-margin-top: 80px;
	}

	@media (max-width: 720px) {
		.layout {
			grid-template-columns: 1fr;
			gap: 12px;
		}

		/* Under the sticky header (61 px, and the status bar when installed). */
		.sections {
			top: calc(61px + env(safe-area-inset-top));
			z-index: 5;
			display: flex;
			gap: 6px;
			overflow-x: auto;
			margin: 0 calc(-1 * var(--space));
			padding: 8px var(--space);
			background: var(--bg);
			scrollbar-width: none;
		}

		.sections a {
			flex: none;
			padding: 6px 12px;
			border: 1px solid var(--border);
			border-radius: 999px;
			background: var(--surface);
			font-size: 0.875rem;
		}

		.sections a.current {
			border-color: transparent;
			background: var(--bar-bg);
		}

		.content :global(section) {
			scroll-margin-top: 116px;
		}
	}
</style>
