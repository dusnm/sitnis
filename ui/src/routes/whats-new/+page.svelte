<script lang="ts">
	// Šta je novo: what each release changed, newest first, from the
	// changelog that ships with the app. Open to everyone; an update's
	// notification opens it.
	import { date } from '#lib/format.ts';
	import { releases } from '#lib/changelog.ts';
	import { appVersion, update } from '#lib/update.svelte.ts';

	// Read: the note above the pages can go.
	update.whatsNew = null;
</script>

<svelte:head><title>Šta je novo · Sitniš</title></svelte:head>

<div class="whats-new stack">
	<header>
		<h1>Šta je novo</h1>
		{#if appVersion}<p class="muted">Koristite verziju {appVersion}.</p>{/if}
	</header>

	{#each releases as r (r.version)}
		<section class="card stack" id={`v${r.version}`}>
			<div class="head">
				<h2>Verzija {r.version}</h2>
				<span class="small muted">{date(`${r.date}T12:00:00`)}</span>
			</div>
			{#if r.action}<div class="notice">{r.action}</div>{/if}
			<ul>
				{#each r.highlights as h (h)}<li>{h}</li>{/each}
			</ul>
		</section>
	{/each}

	<p class="small muted">
		Sve izmene su na <a href="https://github.com/dusnm/sitnis/releases" rel="noopener noreferrer" target="_blank">GitHubu</a>.
	</p>
</div>

<style>
	.whats-new {
		max-width: 720px;
		margin: 0 auto;
	}

	:where(h1, h2, p, ul) {
		margin: 0;
	}

	h2 {
		font-size: 1.1rem;
	}

	.head {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: 12px;
		flex-wrap: wrap;
	}

	ul {
		padding-left: 1.2em;
		display: grid;
		gap: 6px;
	}
</style>
