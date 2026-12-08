<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError, authOptions, post } from '#lib/api.ts';
	import Field from '#lib/components/Field.svelte';
	import { message } from '#lib/messages.ts';
	import { signedIn } from '#lib/session.svelte.ts';
	import type { Session } from '#lib/types.ts';

	let email = $state('');
	let password = $state('');
	let code = $state('');
	let pending = $state<string | null>(null);
	let error = $state('');
	let fields = $state<Record<string, string>>({});
	let busy = $state(false);
	// Recovery by mail, when the server sends it.
	let canRecover = $state(false);
	authOptions()
		.then((o) => (canRecover = o.email))
		.catch(() => {});

	// After deleting the account (Podešavanja → Brisanje naloga).
	const deleted = page.url.searchParams.get('deleted') === '1';

	function next() {
		const n = page.url.searchParams.get('next');
		return n && n.startsWith('/') && !n.startsWith('//') ? n : '/home';
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		fields = {};
		try {
			if (pending) {
				const { data } = await post<Session>('/auth/login/totp', { code: code.replace(/\s/g, '') }, { token: pending });
				signedIn(data);
				await goto(next(), { replace: true });
				return;
			}

			const { data } = await post<Session>('/auth/login', { email, password }, { anonymous: true });
			if (data.totp_required) {
				pending = data.token;
				return;
			}

			signedIn(data);
			await goto(next(), { replace: true });
		} catch (err) {
			if (err instanceof ApiError && err.code === 'invalid_token' && pending) {
				pending = null; // the pending step expired: start over
				code = '';
			}

			error = message(err);
			fields = err instanceof ApiError ? err.fields : {};
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Prijava · Sitniš</title></svelte:head>

<form class="card box stack" onsubmit={submit}>
	<div class="head">
		<img class="logo" src="/logo.svg" alt="" width="72" height="72" />
		<h1>{pending ? 'Potvrda prijave' : 'Prijava'}</h1>
		<p class="muted small">{pending ? 'Unesite šestocifreni kod iz aplikacije za autentifikaciju.' : 'Dobro došli nazad u Sitniš.'}</p>
	</div>

	{#if deleted && !pending}<div class="notice" role="status">Vaš nalog je obrisan.</div>{/if}
	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	{#if pending}
		<Field label="Kod" error={fields.code}>
			<input bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="8" required />
		</Field>
	{:else}
		<Field label="Adresa e-pošte" error={fields.email}>
			<input type="email" bind:value={email} autocomplete="email" required />
		</Field>
		<Field label="Lozinka" error={fields.password}>
			<input type="password" bind:value={password} autocomplete="current-password" required />
		</Field>
		{#if canRecover}<p class="small forgot"><a href="/forgot-password">Zaboravljena lozinka?</a></p>{/if}
	{/if}

	<button class="btn primary wide" disabled={busy}>
		{#if busy}<span class="spinner"></span>{/if}
		{pending ? 'Potvrdi' : 'Prijavi se'}
	</button>

	{#if pending}
		<button type="button" class="btn ghost wide" onclick={() => { pending = null; code = ''; error = ''; }}>Nazad</button>
	{:else}
		<p class="small muted center">
			Nemate nalog? <a href="/register">Registrujte se</a> uz kod iz pozivnice nekoga ko već koristi Sitniš.
		</p>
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
		margin: 12px 0 4px;
	}

	.head p {
		margin: 0;
	}

	.logo {
		display: block;
		width: 72px;
		height: 72px;
		margin: 0 auto;
		border-radius: 15px;
	}

	.wide {
		width: 100%;
	}

	.forgot {
		margin: 4px 0 0 !important;
		text-align: right;
	}

	.center {
		text-align: center;
		/* margin-bottom only: the card's stack spaces it from what's above. */
	margin-bottom: 0;
	}
</style>
