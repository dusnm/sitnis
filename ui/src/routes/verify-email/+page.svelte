<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError, changeEmail, resendVerification, verifyEmail } from '#lib/api.ts';
	import Field from '#lib/components/Field.svelte';
	import { cooldownLeft, emailGated, emailMessage, INVALID_LINK } from '#lib/email.ts';
	import { loadProfile, profile } from '#lib/profile.svelte.ts';
	import { afterVerified, session, signOut } from '#lib/session.svelte.ts';

	// With ?token= (the mailed link): confirm it, signed in or out.
	// Without: the screen an unconfirmed account is kept on.
	const token = page.url.searchParams.get('token') ?? '';

	let phase = $state<'checking' | 'done' | 'invalid' | 'failed'>('checking');
	let verified = $state('');
	let linkError = $state('');

	async function verify() {
		phase = 'checking';
		try {
			const data = await verifyEmail(token);
			verified = data.email;
			phase = 'done';
			// Signed in: a token with sync access, and the confirmed state.
			await afterVerified();
			if (session.signedIn) await loadProfile().catch(() => {});
		} catch (err) {
			if (err instanceof ApiError && err.code === 'invalid_link') phase = 'invalid';
			else {
				phase = 'failed';
				linkError = emailMessage(err);
			}
		}
	}

	if (token) verify();

	// Resend, at most once a minute (the server allows that too).
	let sentAt = $state<number | null>(null);
	let now = $state(Date.now());
	const wait = $derived(cooldownLeft(sentAt, now));
	let busy = $state<'resend' | 'change' | null>(null);
	let error = $state('');
	let note = $state('');

	$effect(() => {
		if (!wait) return;
		const t = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(t);
	});

	async function resend() {
		busy = 'resend';
		error = note = '';
		try {
			const { status } = await resendVerification();
			if (status === 204) {
				// Already confirmed (e.g. on another device).
				await afterVerified();
				await loadProfile().catch(() => {});
				return;
			}
			sentAt = now = Date.now();
			note = 'Poslali smo novi link. Proverite poštu, i folder za neželjenu poštu.';
		} catch (err) {
			error = emailMessage(err, 'resend');
			if (err instanceof ApiError && err.code === 'rate_limited') sentAt = now = Date.now();
		} finally {
			busy = null;
		}
	}

	// Change of address: a typo'd one is fixed here.
	let changing = $state(false);
	let newEmail = $state('');
	let password = $state('');
	let fields = $state<Record<string, string>>({});
	let changedTo = $state('');

	async function change(e: SubmitEvent) {
		e.preventDefault();
		busy = 'change';
		error = note = '';
		fields = {};
		try {
			await changeEmail(newEmail.trim(), password);
			changedTo = newEmail.trim();
			changing = false;
			newEmail = password = '';
			note = `Poslali smo link na novu adresu, ${changedTo}. Adresa se menja kada je potvrdite.`;
		} catch (err) {
			if (err instanceof ApiError && err.code === 'disposable_email') fields = { email: 'disposable' };
			else {
				error = emailMessage(err, 'change');
				if (err instanceof ApiError) fields = err.fields;
			}
		} finally {
			busy = null;
		}
	}

	// Confirmed meanwhile (another tab or device): on to the app.
	const confirmed = $derived(session.signedIn && !!session.me && !emailGated(session.me));
</script>

<svelte:head><title>Potvrda adrese · Sitniš</title></svelte:head>

<div class="card box stack">
	<div class="head">
		<img class="logo" src="/logo.svg" alt="" width="72" height="72" />
		{#if token}
			<h1>Potvrda adrese</h1>
		{:else}
			<h1>Potvrdite adresu e-pošte</h1>
		{/if}
	</div>

	{#if token}
		{#if phase === 'checking'}
			<p class="muted center"><span class="spinner"></span> Proveravam link…</p>
		{:else if phase === 'done'}
			<div class="notice" role="status">Adresa je potvrđena{verified ? `: ${verified}` : ''}.</div>
			<a class="btn primary wide" href={session.signedIn ? '/home' : '/login'}>{session.signedIn ? 'Nastavi' : 'Prijavi se'}</a>
		{:else if phase === 'invalid'}
			<div class="alert" role="alert">{INVALID_LINK}</div>
			{#if session.signedIn}
				<p class="small muted">Možemo da pošaljemo novi link na adresu naloga.</p>
				{#if error}<div class="alert" role="alert">{error}</div>{/if}
				{#if note}<div class="notice" role="status">{note}</div>{/if}
				<button class="btn primary wide" disabled={busy !== null || wait > 0} onclick={resend}>
					{#if busy === 'resend'}<span class="spinner"></span>{/if}
					{wait ? `Pošalji ponovo (${wait} s)` : 'Pošalji ponovo'}
				</button>
				<a class="btn ghost wide" href="/verify-email">Nazad</a>
			{:else}
				<a class="btn wide" href="/login">Prijavi se</a>
				<p class="small muted center">Posle prijave možete zatražiti novi link.</p>
			{/if}
		{:else}
			<div class="alert" role="alert">{linkError}</div>
			<button class="btn primary wide" onclick={verify}>Pokušaj ponovo</button>
		{/if}
	{:else if !session.signedIn}
		<p class="muted center">Otvorite link iz poruke koju ste dobili, ili se prijavite.</p>
		<a class="btn primary wide" href="/login">Prijavi se</a>
	{:else if confirmed}
		<div class="notice" role="status">Adresa je potvrđena.</div>
		<button class="btn primary wide" onclick={() => goto('/home', { replace: true })}>Nastavi</button>
	{:else}
		<p class="muted center">
			Poslali smo link za potvrdu na
			{#if profile.data}<strong class="address">{profile.data.email}</strong>{:else}vašu adresu{/if}. Otvorite je da biste
			nastavili; link važi 48 sati.
		</p>

		{#if error}<div class="alert" role="alert">{error}</div>{/if}
		{#if note}<div class="notice" role="status">{note}</div>{/if}

		{#if changing}
			<form class="stack" onsubmit={change}>
				<Field label="Nova adresa e-pošte" error={fields.email}>
					<input type="email" bind:value={newEmail} autocomplete="email" required />
				</Field>
				<Field label="Lozinka" error={fields.password}>
					<input type="password" bind:value={password} autocomplete="current-password" required />
				</Field>
				<p class="small muted hint">Link stiže na novu adresu; dok je ne potvrdite, ostaje stara.</p>
				<button class="btn primary wide" disabled={busy !== null}>
					{#if busy === 'change'}<span class="spinner"></span>{/if}
					Promeni adresu
				</button>
				<button type="button" class="btn ghost wide" onclick={() => { changing = false; fields = {}; error = ''; }}>Otkaži</button>
			</form>
		{:else}
			<button class="btn primary wide" disabled={busy !== null || wait > 0} onclick={resend}>
				{#if busy === 'resend'}<span class="spinner"></span>{/if}
				{wait ? `Pošalji ponovo (${wait} s)` : 'Pošalji ponovo'}
			</button>
			<button class="btn wide" disabled={busy !== null} onclick={() => { changing = true; error = note = ''; }}>Promeni adresu</button>
			<button class="btn ghost wide" onclick={signOut}>Odjavi se</button>
			<p class="small muted center">Ne stiže? Proverite folder za neželjenu poštu. <a href="/settings">Podešavanja</a></p>
		{/if}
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

	.hint {
		margin: 0;
	}

	.wide {
		width: 100%;
	}

	.center {
		text-align: center;
		margin-bottom: 0;
	}
</style>
