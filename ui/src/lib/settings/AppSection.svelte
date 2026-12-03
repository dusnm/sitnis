<script lang="ts">
	import { install, promptInstall } from '#lib/install.svelte.ts';
</script>

<section class="card stack" id="aplikacija" aria-labelledby="aplikacija-title">
	<h2 id="aplikacija-title">Aplikacija</h2>
	{#if install.installed}
		<p class="muted">Sitniš je instaliran na ovom uređaju.</p>
	{:else if install.available}
		<p class="muted">Instalirajte Sitniš kao aplikaciju: dobija svoju ikonicu, otvara se preko celog ekrana i odmah je spreman za skeniranje.</p>
		<div><button class="btn primary" onclick={promptInstall}>Instaliraj aplikaciju</button></div>
	{:else if install.ios}
		<p class="muted">
			Da biste instalirali Sitniš kao aplikaciju, u Safariju dodirnite <strong>Deli</strong> (kvadrat sa strelicom), pa
			<strong>Dodaj na početni ekran</strong>.
		</p>
	{:else}
		<p class="muted">
			Sitniš možete instalirati kao aplikaciju iz menija pregledača (npr. <strong>Instaliraj aplikaciju</strong> ili
			<strong>Dodaj na početni ekran</strong>).
		</p>
	{/if}
</section>

<style>
	h2,
	p {
		margin: 0;
	}
</style>
