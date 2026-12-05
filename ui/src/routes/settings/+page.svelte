<script lang="ts">
	import AppSection from '#lib/settings/AppSection.svelte';
	import AppearanceSection from '#lib/settings/AppearanceSection.svelte';
	import InvitesSection from '#lib/settings/InvitesSection.svelte';
	import ProfileSection from '#lib/settings/ProfileSection.svelte';
	import ReportsSection from '#lib/settings/ReportsSection.svelte';
	import SecuritySection from '#lib/settings/SecuritySection.svelte';
	import SessionsSection from '#lib/settings/SessionsSection.svelte';

	const sections = [
		{ id: 'profil', label: 'Profil' },
		{ id: 'izgled', label: 'Izgled' },
		{ id: 'izvestaji', label: 'Izveštaji' },
		{ id: 'bezbednost', label: 'Bezbednost' },
		{ id: 'pozivnice', label: 'Pozivnice' },
		{ id: 'sesije', label: 'Sesije' },
		{ id: 'aplikacija', label: 'Aplikacija' }
	];
</script>

<svelte:head><title>Podešavanja · Sitniš</title></svelte:head>

<h1>Podešavanja</h1>

<div class="layout">
	<nav class="sections" aria-label="Odeljci podešavanja">
		{#each sections as s (s.id)}
			<a href={`#${s.id}`}>{s.label}</a>
		{/each}
	</nav>

	<div class="stack content">
		<ProfileSection />
		<AppearanceSection />
		<ReportsSection />
		<SecuritySection />
		<InvitesSection />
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

		.sections {
			top: 0;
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

		.content :global(section) {
			scroll-margin-top: 60px;
		}
	}
</style>
