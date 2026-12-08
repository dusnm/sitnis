<script lang="ts">
	import { ApiError, forgotPassword } from '#lib/api.ts';
	import Field from '#lib/components/Field.svelte';
	import { emailMessage, FORGOT_SENT } from '#lib/email.ts';

	let email = $state('');
	let error = $state('');
	let fields = $state<Record<string, string>>({});
	let busy = $state(false);
	let sent = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		fields = {};
		try {
			await forgotPassword(email.trim());
			sent = true;
		} catch (err) {
			error = emailMessage(err, 'forgot');
			fields = err instanceof ApiError ? err.fields : {};
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Zaboravljena lozinka · Sitniš</title></svelte:head>

<form class="card box stack" onsubmit={submit}>
	<div class="head">
		<img class="logo" src="/logo.svg" alt="" width="72" height="72" />
		<h1>Zaboravljena lozinka</h1>
		<p class="muted small">Pošaljite sebi link za novu lozinku.</p>
	</div>

	{#if sent}
		<div class="notice" role="status">{FORGOT_SENT}</div>
		<p class="small muted">Link važi sat vremena. Ne stiže? Proverite folder za neželjenu poštu.</p>
		<a class="btn primary wide" href="/login">Nazad na prijavu</a>
	{:else}
		{#if error}<div class="alert" role="alert">{error}</div>{/if}

		<Field label="Adresa e-pošte" error={fields.email}>
			<input type="email" bind:value={email} autocomplete="email" required />
		</Field>

		<button class="btn primary wide" disabled={busy}>
			{#if busy}<span class="spinner"></span>{/if}
			Pošalji link
		</button>
		<p class="small muted center"><a href="/login">Nazad na prijavu</a></p>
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

	.center {
		text-align: center;
		margin-bottom: 0;
	}
</style>
