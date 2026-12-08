<script lang="ts">
	import AppSection from '#lib/settings/AppSection.svelte';
	import AppearanceSection from '#lib/settings/AppearanceSection.svelte';
	import InvitesSection from '#lib/settings/InvitesSection.svelte';
	import NotificationsSection from '#lib/settings/NotificationsSection.svelte';
	import ProfileSection from '#lib/settings/ProfileSection.svelte';
	import ReportsSection from '#lib/settings/ReportsSection.svelte';
	import SecuritySection from '#lib/settings/SecuritySection.svelte';
	import SessionsSection from '#lib/settings/SessionsSection.svelte';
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
		{ id: 'aplikacija', label: 'Aplikacija' }
	];

	// Until the address is confirmed, the server allows only these.
	const whileGated = ['profil', 'izgled', 'sesije', 'aplikacija'];
	const gated = $derived(emailGated(session.me));
	const sections = $derived(gated ? all.filter((s) => whileGated.includes(s.id)) : all);
	const shown = (id: string) => sections.some((s) => s.id === id);

	// The section being read: the last one whose top has passed the sticky
	// header, or the last of all at the bottom of the page. Its link is
	// highlighted, and on phones scrolled into view in the row of chips.
	let current = $state(all[0].id);
	let nav = $state<HTMLElement>();

	$effect(() => {
		let frame = 0;
		const update = () => {
			frame = 0;
			// Below the sticky header (and on phones the row of chips).
			const offset = window.innerWidth <= 720 ? 124 : 96;
			let id = sections[0].id;
			for (const s of sections) {
				const el = document.getElementById(s.id);
				if (el && el.getBoundingClientRect().top <= offset) id = s.id;
			}
			if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4) id = sections[sections.length - 1].id;
			current = id;
		};
		const onScroll = () => (frame ||= requestAnimationFrame(update));

		update();
		window.addEventListener('scroll', onScroll, { passive: true });
		window.addEventListener('resize', onScroll);

		return () => {
			window.removeEventListener('scroll', onScroll);
			window.removeEventListener('resize', onScroll);
			cancelAnimationFrame(frame);
		};
	});

	// On phones the links are a scrolling row: keep the current one in it.
	$effect(() => {
		const link = nav?.querySelector<HTMLElement>(`a[href="#${current}"]`);
		if (nav && link && nav.scrollWidth > nav.clientWidth) {
			nav.scrollTo({ left: link.offsetLeft - (nav.clientWidth - link.offsetWidth) / 2, behavior: 'smooth' });
		}
	});
</script>

<svelte:head><title>Podešavanja · Sitniš</title></svelte:head>

<h1>Podešavanja</h1>

{#if gated}
	<div class="notice">Ostala podešavanja su dostupna kada <a href="/verify-email">potvrdite adresu e-pošte</a>.</div>
{/if}

<div class="layout">
	<nav class="sections" aria-label="Odeljci podešavanja" bind:this={nav}>
		{#each sections as s (s.id)}
			<a href={`#${s.id}`} class:current={current === s.id} aria-current={current === s.id ? 'location' : undefined}>{s.label}</a>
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
