<script lang="ts">
	import { ask } from '#lib/dialog.svelte.ts';
	import { ApiError, changeEmail, del, put } from '#lib/api.ts';
	import { emailMessage } from '#lib/email.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import Field from '#lib/components/Field.svelte';
	import { fieldMessage, message } from '#lib/messages.ts';
	import { profile, setProfile } from '#lib/profile.svelte.ts';
	import { loadHousehold, session } from '#lib/session.svelte.ts';
	import type { Profile } from '#lib/types.ts';

	const ACCEPT = 'image/jpeg,image/png,image/webp,image/heic,image/heif,.heic,.heif';

	let name = $state('');
	let nameError = $state('');
	let error = $state('');
	let busy = $state<'name' | 'photo' | 'remove' | null>(null);
	let saved = $state(false);
	let input = $state<HTMLInputElement>();

	// The form starts from the profile once it loads. Only then: an empty
	// field is the user's edit, not a reason to refill it, and reloads of
	// the profile (e.g. after making an invite) mustn't undo typing.
	let filledFor = '';
	$effect(() => {
		const p = profile.data;
		if (p && p.id !== filledFor) {
			filledFor = p.id;
			name = p.display_name;
		}
	});

	const changed = $derived(!!profile.data && name.trim() !== profile.data.display_name);

	// The address: changed by a link mailed to the new one, so only when
	// the server sends mail.
	const mailOn = $derived(session.me?.email_required ?? false);
	let changing = $state(false);
	let newEmail = $state('');
	let password = $state('');
	let emailBusy = $state(false);
	let emailError = $state('');
	let emailFields = $state<Record<string, string>>({});
	let emailSent = $state('');

	function startChange() {
		changing = true;
		emailError = emailSent = '';
		emailFields = {};
	}

	async function saveEmail(e: SubmitEvent) {
		e.preventDefault();
		emailBusy = true;
		emailError = '';
		emailFields = {};
		try {
			const to = newEmail.trim();
			await changeEmail(to, password);
			emailSent = `Poslali smo link na novu adresu, ${to}. Adresa se menja kada je potvrdite.`;
			changing = false;
			newEmail = password = '';
		} catch (err) {
			if (err instanceof ApiError && err.code === 'disposable_email') emailFields = { email: 'disposable' };
			else {
				emailError = emailMessage(err, 'change');
				if (err instanceof ApiError) emailFields = err.fields;
			}
		} finally {
			emailBusy = false;
		}
	}

	async function after(p: Profile) {
		setProfile(p);
		// Members' names and photos are shown from the household.
		await loadHousehold().catch(() => {});
	}

	async function saveName(e: SubmitEvent) {
		e.preventDefault();
		busy = 'name';
		error = nameError = '';
		saved = false;
		try {
			const { data } = await put<Profile>('/profile', { display_name: name.trim() });
			await after(data);
			name = data.display_name;
			saved = true;
		} catch (err) {
			if (err instanceof ApiError && err.fields.display_name) nameError = fieldMessage(err.fields.display_name) ?? '';
			else error = message(err);
		} finally {
			busy = null;
		}
	}

	async function upload(e: Event) {
		const el = e.currentTarget as HTMLInputElement;
		const file = el.files?.[0];
		el.value = '';
		if (!file) return;

		busy = 'photo';
		error = '';
		try {
			const { data } = await put<Profile>('/profile/photo', undefined, { raw: file });
			await after(data);
		} catch (err) {
			error = message(err, 'photo');
		} finally {
			busy = null;
		}
	}

	async function remove() {
		if (!(await ask({ title: 'Ukloniti profilnu fotografiju?', confirm: 'Ukloni', danger: true }))) return;
		busy = 'remove';
		error = '';
		try {
			await del('/profile/photo');
			if (profile.data) await after({ ...profile.data, photo_version: undefined });
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}
</script>

<section class="card stack" id="profil" aria-labelledby="profil-title">
	<h2 id="profil-title">Profil</h2>

	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	{#if profile.data}
		<div class="photo">
			<Avatar userID={profile.data.id} version={profile.data.photo_version} name={profile.data.display_name} size={88} />
			<div class="stack-tight">
				<div class="row">
					<button type="button" class="btn small" disabled={busy !== null} onclick={() => input?.click()}>
						{#if busy === 'photo'}<span class="spinner"></span>{/if}
						{profile.data.photo_version ? 'Promeni fotografiju' : 'Dodaj fotografiju'}
					</button>
					{#if profile.data.photo_version}
						<button type="button" class="btn small ghost danger" disabled={busy !== null} onclick={remove}>Ukloni</button>
					{/if}
				</div>
				<p class="small muted">JPG, PNG, WebP ili HEIC, do 15 MB. Čuva se kvadratni isečak sa sredine.</p>
			</div>
			<input bind:this={input} type="file" accept={ACCEPT} hidden onchange={upload} />
		</div>

		<form class="stack-tight" onsubmit={saveName}>
			<label class="field">
				<span>Ime i prezime</span>
				<div class="row">
					<input class="grow" bind:value={name} maxlength="100" required autocomplete="name" oninput={() => (saved = false)} />
					<button class="btn primary" disabled={!changed || busy !== null}>
						{#if busy === 'name'}<span class="spinner"></span>{/if} Sačuvaj
					</button>
				</div>
				{#if nameError}<small class="error">{nameError}</small>{/if}
			</label>
			{#if saved}<p class="small muted" role="status">Ime je sačuvano.</p>{/if}
		</form>

		<div class="stack divider">
			<div>
				<div class="small muted">Adresa e-pošte</div>
				<div class="spread">
					<strong class="address">{profile.data.email}</strong>
					{#if mailOn || profile.data.email_verified}
						<span class="badge" class:on={profile.data.email_verified}>{profile.data.email_verified ? 'Potvrđena' : 'Nepotvrđena'}</span>
					{/if}
				</div>
			</div>
			{#if mailOn && !profile.data.email_verified}
				<p class="small muted">Potvrdite je linkom iz poruke koju smo poslali. <a href="/verify-email">Pošalji ponovo</a></p>
			{/if}
			{#if emailSent}<div class="notice" role="status">{emailSent}</div>{/if}
			{#if !mailOn}
				<p class="small muted">Slanje pošte nije podešeno na serveru, pa adresa ne može da se promeni.</p>
			{/if}
			{#if changing && mailOn}
				<form class="stack" onsubmit={saveEmail}>
					{#if emailError}<div class="alert" role="alert">{emailError}</div>{/if}
					<div class="two">
						<Field label="Nova adresa e-pošte" error={emailFields.email}>
							<input type="email" bind:value={newEmail} autocomplete="email" required />
						</Field>
						<Field label="Lozinka" error={emailFields.password}>
							<input type="password" bind:value={password} autocomplete="current-password" required />
						</Field>
					</div>
					<p class="small muted">Link stiže na novu adresu, a obaveštenje na staru. Adresa se menja kada otvorite link.</p>
					<div class="row">
						<button class="btn primary" disabled={emailBusy}>{#if emailBusy}<span class="spinner"></span>{/if} Pošalji link</button>
						<button type="button" class="btn ghost" onclick={() => (changing = false)}>Otkaži</button>
					</div>
				</form>
			{:else}
				<div><button type="button" class="btn small" disabled={!mailOn} onclick={startChange}>Promeni adresu</button></div>
			{/if}
		</div>
	{:else}
		<p class="muted"><span class="spinner"></span> Učitavanje…</p>
	{/if}
</section>

<style>
	/* :where() keeps the reset below .stack's spacing between blocks. */
	:where(h2) {
		margin: 0;
	}

	.photo {
		display: flex;
		align-items: center;
		gap: 16px;
	}

	.stack-tight > * + * {
		margin-top: 6px;
	}

	.stack-tight p {
		margin-bottom: 0;
	}

	.grow {
		flex: 1;
		min-width: 0;
	}

	.error {
		color: var(--danger);
	}

	.divider {
		padding-top: var(--space);
		border-top: 1px solid var(--border);
	}

	.divider p {
		margin-bottom: 0;
	}

	.address {
		min-width: 0;
		overflow-wrap: anywhere;
	}

	.badge.on {
		background: var(--accent-soft);
		color: var(--accent-strong);
	}

	.two {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 12px;
	}

	@media (max-width: 720px) {
		.two {
			grid-template-columns: 1fr;
		}
	}
</style>
