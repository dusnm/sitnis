<script lang="ts">
	import { install, promptInstall } from '#lib/install.svelte.ts';
	import { appVersion } from '#lib/update.svelte.ts';

	// In the desktop app, the version is the server's: the window shows the
	// UI it serves, and the app itself is released under the same number.
</script>

<section class="card stack" id="aplikacija" aria-labelledby="aplikacija-title">
	<h2 id="aplikacija-title">Aplikacija</h2>
	{#if install.desktop}
		<p class="small muted">Aplikacija za računar{#if appVersion}, verzija {appVersion}{/if}</p>
	{:else if install.installed}
		<p class="small muted">Sitniš je instaliran na ovom uređaju.</p>
	{:else if install.available}
		<p class="small muted">Instalirajte Sitniš kao aplikaciju: dobija svoju ikonicu, otvara se preko celog ekrana i odmah je spreman za skeniranje.</p>
		<div><button class="btn primary" onclick={promptInstall}>Instaliraj aplikaciju</button></div>
	{:else if install.ios}
		<p class="small muted">
			Da biste instalirali Sitniš kao aplikaciju, u Safariju dodirnite <strong>Deli</strong> (kvadrat sa strelicom), pa
			<strong>Dodaj na početni ekran</strong>.
		</p>
	{:else}
		<p class="small muted">
			Sitniš možete instalirati kao aplikaciju iz menija pregledača (npr. <strong>Instaliraj aplikaciju</strong> ili
			<strong>Dodaj na početni ekran</strong>).
		</p>
	{/if}
	<p class="small muted">Autor, licenca i softver otvorenog koda na kom je Sitniš napravljen: <a href="/about">O aplikaciji</a>.</p>
</section>

<style>
	/* :where() keeps the reset below .stack's spacing between blocks. */
	:where(h2, p) {
		margin: 0;
	}
</style>
