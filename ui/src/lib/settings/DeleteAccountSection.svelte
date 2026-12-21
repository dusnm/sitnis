<script lang="ts">
	import { goto } from '$app/navigation';
	import { ApiError, clearSession } from '#lib/api.ts';
	import { confirmsDeletion, deleteAccount, farewell } from '#lib/account.ts';
	import { downloadable, pending, watchExports } from '#lib/exports.ts';
	import { date } from '#lib/format.ts';
	import { forgetPush } from '#lib/inbox.svelte.ts';
	import { memberChoices, shared } from '#lib/members.ts';
	import { fieldMessage, message } from '#lib/messages.ts';
	import { profile } from '#lib/profile.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import { DELETE_PHRASE, type DataExport } from '#lib/types.ts';

	const totpOn = $derived(profile.data?.totp_enabled ?? false);
	// With others in the household, the user's expenses can go to one of them.
	const isShared = $derived(shared(session.household));
	const others = $derived(memberChoices(session.household).filter((c) => c.id !== session.userID));

	// A copy being prepared holds the deletion until it's ready; a ready
	// one goes with the account.
	let exports = $state<DataExport[]>([]);
	$effect(() => watchExports((l) => (exports = l), () => {}));
	const preparing = $derived(pending(exports));
	const ready = $derived(exports.find((e) => downloadable(e)));

	let expenses = $state<'give' | 'delete'>('give');
	let giveTo = $state('');
	let password = $state('');
	let code = $state('');
	let confirm = $state('');
	let busy = $state(false);
	let error = $state('');
	let fields = $state<Record<string, string>>({});
	const confirmed = $derived(confirmsDeletion(confirm));

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!confirmed || preparing) return;
		busy = true;
		error = '';
		fields = {};
		try {
			await deleteAccount({
				password,
				code: totpOn ? code.replace(/\s/g, '') : undefined,
				give_to: isShared && expenses === 'give' ? giveTo : undefined,
				confirm
			});

			// The server ended every session: end this one here as signing
			// out does, and say so on the sign-in page.
			farewell.leaving = true;
			forgetPush();
			clearSession();
			session.signedIn = false;
			session.household = null;
			session.me = null;
			await goto('/login?deleted=1', { replaceState: true });
		} catch (err) {
			error = message(err, 'delete');
			if (err instanceof ApiError) fields = err.fields;
		} finally {
			busy = false;
			farewell.leaving = false;
		}
	}
</script>

<section class="card stack" id="brisanje" aria-labelledby="brisanje-title">
	<h2 id="brisanje-title">Brisanje naloga</h2>
	<p>Brisanje je trenutno i trajno: obrisan nalog ne može da se vrati.</p>
	<ul class="small facts">
		<li>Brišu se vaš profil, sesije i izveštaji.</li>
		<li>Brišu se i vaši troškovi{isShared ? ', osim ako ih predate drugom članu' : ''}.</li>
		<li>Troškovi koje ste uneli za druge članove ostaju njima.</li>
		<li>Na vašu adresu e-pošte stiže potvrda da je nalog obrisan.</li>
	</ul>
	<p class="small"><a href="/files#podaci">Preuzmite svoje podatke</a> pre brisanja, ako želite da ih sačuvate.</p>

	{#if preparing}
		<div class="notice" role="status">Vaši podaci se još pripremaju. Nalog možete obrisati kada budu spremni.</div>
	{:else if ready}
		<div class="notice" role="status">
			Vaša kopija podataka{ready.expires_at ? ` (do ${date(ready.expires_at)})` : ''} briše se zajedno s nalogom.
			<a href="/files#podaci">Preuzmite je</a> pre brisanja.
		</div>
	{/if}

	<form class="stack" onsubmit={submit}>
		{#if error}<div class="alert" role="alert">{error}</div>{/if}

		<fieldset class="stack" disabled={preparing || busy}>
			{#if isShared}
				<fieldset>
					<legend>Šta da radimo sa vašim troškovima?</legend>
					<div class="choice">
						<input type="radio" id="brisanje-give" name="delete-expenses" value="give" bind:group={expenses} />
						<label for="brisanje-give">Predajte ih članu:</label>
						<select
							aria-label="Član kome predajete troškove"
							bind:value={giveTo}
							disabled={expenses !== 'give'}
							required={expenses === 'give'}
						>
							<option value="" disabled>Izaberite člana</option>
							{#each others as m (m.id)}
								<option value={m.id}>{m.label}</option>
							{/each}
						</select>
					</div>
					<div class="choice">
						<input type="radio" id="brisanje-delete" name="delete-expenses" value="delete" bind:group={expenses} />
						<label for="brisanje-delete">Obrišite ih</label>
					</div>
					{#if fields.give_to}<small class="error">{fieldMessage(fields.give_to)}</small>{/if}
				</fieldset>
			{/if}

			<div class="two">
				<label class="field">
					<span>Lozinka</span>
					<input type="password" bind:value={password} autocomplete="current-password" required />
				</label>
				{#if totpOn}
					<label class="field">
						<span>Kod iz aplikacije za autentifikaciju</span>
						<input class="otp" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="8" required />
					</label>
				{/if}
			</div>

			<label class="field">
				<span>Upišite <strong>{DELETE_PHRASE}</strong> da potvrdite</span>
				<input bind:value={confirm} autocomplete="off" autocapitalize="off" spellcheck="false" required />
			</label>

			<div>
				<button class="btn destroy" disabled={!confirmed || busy || preparing}>
					{#if busy}<span class="spinner"></span>{/if}
					Obriši nalog
				</button>
			</div>
		</fieldset>
	</form>
</section>

<style>
	/* :where() keeps the reset below .stack's spacing between blocks. */
	:where(h2, p) {
		margin: 0;
	}

	/* Closer to the warning it spells out than the stack's spacing, but
	   not touching it. */
	.facts {
		margin: 8px 0 0;
		padding-left: 1.2em;
	}

	fieldset {
		border: 0;
		margin-inline: 0;
		margin-bottom: 0;
		padding: 0;
		min-width: 0;
	}

	legend {
		font-weight: 600;
		padding: 0;
		margin-bottom: 8px;
	}

	.choice {
		display: flex;
		flex-wrap: wrap;
		gap: 10px;
		align-items: center;
	}

	.choice + .choice {
		margin-top: 8px;
	}

	/* Not the text fields' box (app.css styles every input). */
	.choice input {
		flex: none;
		width: 18px;
		height: 18px;
		min-height: 0;
		margin: 0;
		padding: 0;
		accent-color: var(--accent);
	}

	.choice label {
		cursor: pointer;
	}

	.choice select {
		width: auto;
		min-width: 180px;
	}

	.two {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 12px;
	}

	.otp {
		max-width: 12ch;
		letter-spacing: 0.2em;
	}

	.error {
		color: var(--danger);
	}

	/* The one red button: deleting can't be undone. */
	.destroy {
		background: var(--danger);
		border-color: var(--danger);
		color: var(--on-accent);
	}

	.destroy:hover:not(:disabled) {
		background: color-mix(in srgb, var(--danger) 85%, black);
	}

	@media (max-width: 720px) {
		.two {
			grid-template-columns: 1fr;
		}
	}
</style>
