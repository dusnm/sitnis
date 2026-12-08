<script lang="ts">
	import { page } from '$app/state';
	import { ApiError, clearSession, resetPassword } from '#lib/api.ts';
	import { emailMessage, INVALID_LINK } from '#lib/email.ts';
	import { fieldMessage } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';

	const token = page.url.searchParams.get('token') ?? '';

	let password = $state('');
	let repeat = $state('');
	let code = $state('');
	// The account has two-factor sign-in: the server asked for a code.
	let needsCode = $state(false);
	let error = $state('');
	let fields = $state<Record<string, string>>({});
	let busy = $state(false);
	let done = $state(false);
	let invalid = $state(!token);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		fields = {};
		if (password !== repeat) {
			fields = { repeat: 'Lozinke se ne poklapaju.' };
			return;
		}

		busy = true;
		try {
			await resetPassword(token, password, needsCode ? code.replace(/\s/g, '') : undefined);
			// Every session ended, this one too.
			if (session.signedIn) {
				clearSession();
				session.signedIn = false;
				session.household = null;
				session.me = null;
			}
			done = true;
		} catch (err) {
			if (err instanceof ApiError && err.code === 'invalid_link') invalid = true;
			else {
				if (err instanceof ApiError && err.code === 'totp_required') needsCode = true;
				error = emailMessage(err, 'reset');
				if (err instanceof ApiError) fields = err.fields;
			}
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Nova lozinka · Sitniš</title></svelte:head>

<form class="card box stack" onsubmit={submit}>
	<div class="head">
		<img class="logo" src="/logo.svg" alt="" width="72" height="72" />
		<h1>Nova lozinka</h1>
	</div>

	{#if done}
		<div class="notice" role="status">Lozinka je promenjena. Svi uređaji su odjavljeni; prijavite se novom lozinkom.</div>
		<a class="btn primary wide" href="/login">Prijavi se</a>
	{:else if invalid}
		<div class="alert" role="alert">{INVALID_LINK}</div>
		<a class="btn primary wide" href="/forgot-password">Zatraži novi link</a>
	{:else}
		{#if error}<div class="alert" role="alert">{error}</div>{/if}

		<label class="field">
			<span>Nova lozinka</span>
			<input type="password" bind:value={password} autocomplete="new-password" minlength="8" maxlength="1024" required />
			{#if fields.password}<small class="error">{fieldMessage(fields.password)}</small>{/if}
		</label>
		<label class="field">
			<span>Ponovite novu lozinku</span>
			<input type="password" bind:value={repeat} autocomplete="new-password" required />
			{#if fields.repeat}<small class="error">{fields.repeat}</small>{/if}
		</label>
		<p class="small muted hint">Najmanje 8 znakova.</p>
		{#if needsCode}
			<label class="field">
				<span>Kod iz aplikacije za autentifikaciju</span>
				<!-- svelte-ignore a11y_autofocus -->
				<input class="otp" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="8" required autofocus />
			</label>
		{/if}

		<button class="btn primary wide" disabled={busy}>
			{#if busy}<span class="spinner"></span>{/if}
			Promeni lozinku
		</button>
	{/if}
</form>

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

	.hint {
		margin: 0;
	}

	.otp {
		max-width: 12ch;
		letter-spacing: 0.2em;
	}

	.error {
		color: var(--danger);
	}

	.wide {
		width: 100%;
	}
</style>
