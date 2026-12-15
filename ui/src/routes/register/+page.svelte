<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError, get, post } from '#lib/api.ts';
	import Field from '#lib/components/Field.svelte';
	import { inviteCode } from '#lib/invites.ts';
	import { appLink, onComputer } from '#lib/desktop.ts';
	import { message } from '#lib/messages.ts';
	import { signedIn } from '#lib/session.svelte.ts';
	import type { Session } from '#lib/types.ts';

	let email = $state('');
	let name = $state('');
	let password = $state('');
	let error = $state('');
	let fields = $state<Record<string, string>>({});
	let busy = $state(false);

	// Registration is by invitation: an invite link carries the code
	// (/register?invite=…); from the login page it's typed or pasted.
	const linked = inviteCode(page.url.searchParams.get('invite') ?? '');
	let code = $state(linked);
	let codeInput = $state<HTMLInputElement>();
	let check = $state<'idle' | 'checking' | 'valid' | 'invalid'>('idle');
	let checked = '';
	let inviter = $state('');

	// Asks the server whether the code can be used and who sent it: when the
	// page opens with one and when the field is left with a new one.
	async function checkCode() {
		const c = inviteCode(code);
		if (c !== code) code = c; // a pasted link becomes its code
		if (c === checked) return;
		checked = c;
		inviter = '';
		if (!c) {
			check = 'idle';
			return;
		}

		check = 'checking';
		try {
			const { data } = await get<{ invited_by: string }>(`/auth/invites/${encodeURIComponent(c)}`, { anonymous: true });
			if (checked !== c) return;
			inviter = data.invited_by;
			check = 'valid';
		} catch (err) {
			if (checked !== c) return;
			// Only a definite "no" marks it; on other errors the server
			// checks again on submit.
			check = err instanceof ApiError && err.status === 404 ? 'invalid' : 'idle';
		}
	}

	if (linked) checkCode();

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		code = inviteCode(code);
		busy = true;
		error = '';
		fields = {};
		try {
			const { data } = await post<Session>(
				'/auth/register',
				{ email, display_name: name.trim(), password, invite: code },
				{ anonymous: true }
			);
			signedIn(data);
			await goto('/home', { replace: true });
		} catch (err) {
			if (err instanceof ApiError && err.code === 'disposable_email') {
				// Shown at the field (fieldMessage turns this into the Serbian message).
				fields = { ...err.fields, email: 'disposable' };
				return;
			}

			if (err instanceof ApiError && err.code === 'invalid_invite') {
				checked = code;
				check = 'invalid';
				codeInput?.focus();
			} else {
				error = message(err, 'register');
			}

			fields = err instanceof ApiError ? err.fields : {};
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Novi nalog · Sitniš</title></svelte:head>

<form class="card box stack" onsubmit={submit}>
	<div class="head">
		<img class="logo" src="/logo.svg" alt="" width="72" height="72" />
		<h1>Novi nalog</h1>
		<p class="muted small">Pratite troškove skeniranjem fiskalnih računa.</p>
	</div>

	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	<div class="code-field">
		<Field label="Kod za registraciju" error={fields.invite}>
			<input
				bind:this={codeInput}
				bind:value={code}
				onchange={checkCode}
				class="code"
				required
				maxlength="300"
				autocomplete="off"
				autocapitalize="off"
				spellcheck="false"
				aria-invalid={check === 'invalid'}
				aria-describedby="code-note"
			/>
		</Field>
		<p class="small note" id="code-note" class:muted={check !== 'invalid'} class:bad={check === 'invalid'} aria-live="polite">
			{#if check === 'checking'}
				<span class="spinner"></span> Proveravam kod…
			{:else if check === 'valid'}
				{#if inviter}Pozvao/la vas je <strong>{inviter}</strong>.{:else}Kod je važeći.{/if}
			{:else if check === 'invalid'}
				Kod nije važeći: ne postoji, već je iskorišćen ili je opozvan.
			{:else}
				Kod je u pozivnici koju ste dobili; možete nalepiti i ceo link.
			{/if}
		</p>
		{#if linked && onComputer}
			<p class="small muted">Imate Sitniš za računar? <a href={appLink(page.url)}>Otvorite poziv u aplikaciji</a>.</p>
		{/if}
	</div>

	<Field label="Ime" error={fields.display_name}>
		<input bind:value={name} autocomplete="name" maxlength="100" required />
	</Field>
	<Field label="Adresa e-pošte" error={fields.email}>
		<input type="email" bind:value={email} autocomplete="email" required />
	</Field>
	<Field label="Lozinka" error={fields.password}>
		<input type="password" bind:value={password} autocomplete="new-password" minlength="8" required />
	</Field>
	<p class="small muted hint">Najmanje 8 znakova.</p>

	<button class="btn primary wide" disabled={busy}>
		{#if busy}<span class="spinner"></span>{/if}
		Napravi nalog
	</button>
	<p class="small muted center">Već imate nalog? <a href="/login">Prijavite se</a></p>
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

	.head p,
	.hint {
		margin: 0;
	}

	.hint {
		margin-top: 4px !important;
	}

	.logo {
		display: block;
		width: 72px;
		height: 72px;
		margin: 0 auto;
		border-radius: 15px;
	}

	.code {
		font-family: ui-monospace, monospace;
	}

	.note {
		margin: 4px 0 0;
	}

	.bad {
		color: var(--danger);
	}

	.wide {
		width: 100%;
	}

	.center {
		text-align: center;
		/* margin-bottom only: the card's stack spaces it from what's above. */
	margin-bottom: 0;
	}
</style>
