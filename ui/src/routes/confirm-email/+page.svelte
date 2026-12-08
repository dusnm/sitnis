<script lang="ts">
	import { page } from '$app/state';
	import { ApiError, confirmEmailChange } from '#lib/api.ts';
	import { emailMessage, INVALID_LINK } from '#lib/email.ts';
	import { loadProfile } from '#lib/profile.svelte.ts';
	import { afterVerified, session } from '#lib/session.svelte.ts';

	// The link mailed to the new address when changing it.
	const token = page.url.searchParams.get('token') ?? '';

	let phase = $state<'checking' | 'done' | 'invalid' | 'failed'>(token ? 'checking' : 'invalid');
	let address = $state('');
	let error = $state('');

	async function confirm() {
		phase = 'checking';
		try {
			address = (await confirmEmailChange(token)).email;
			phase = 'done';
			// The new address is confirmed too: a full token and the new state.
			await afterVerified();
			if (session.signedIn) await loadProfile().catch(() => {});
		} catch (err) {
			if (err instanceof ApiError && err.code === 'invalid_link') phase = 'invalid';
			else {
				phase = 'failed';
				error = emailMessage(err, 'confirm');
			}
		}
	}

	if (token) confirm();
</script>

<svelte:head><title>Promena adrese · Sitniš</title></svelte:head>

<div class="card box stack">
	<div class="head">
		<img class="logo" src="/logo.svg" alt="" width="72" height="72" />
		<h1>Promena adrese</h1>
	</div>

	{#if phase === 'checking'}
		<p class="muted center"><span class="spinner"></span> Proveravam link…</p>
	{:else if phase === 'done'}
		<div class="notice" role="status">
			Adresa je promenjena. Nova adresa naloga je <strong class="address">{address}</strong>.
		</div>
		<p class="small muted">Ostali uređaji su odjavljeni.</p>
		<a class="btn primary wide" href={session.signedIn ? '/settings#profil' : '/login'}>{session.signedIn ? 'Nastavi' : 'Prijavi se'}</a>
	{:else if phase === 'invalid'}
		<div class="alert" role="alert">{INVALID_LINK}</div>
		<p class="small muted">Promenu adrese možete zatražiti ponovo u Podešavanjima.</p>
		<a class="btn wide" href={session.signedIn ? '/settings#profil' : '/login'}>{session.signedIn ? 'Podešavanja' : 'Prijavi se'}</a>
	{:else}
		<div class="alert" role="alert">{error}</div>
		<button class="btn primary wide" onclick={confirm}>Pokušaj ponovo</button>
	{/if}
</div>

<style>
	.box {
		width: min(400px, 100%);
		padding: 28px;
	}

	.head {
		text-align: center;
	}

	.head h1 {
		margin: 12px 0 0;
	}

	.logo {
		display: block;
		width: 72px;
		height: 72px;
		margin: 0 auto;
		border-radius: 15px;
	}

	.address {
		overflow-wrap: anywhere;
	}

	.wide {
		width: 100%;
	}

	.center {
		text-align: center;
		margin-bottom: 0;
	}
</style>
