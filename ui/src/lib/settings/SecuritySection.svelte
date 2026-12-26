<script lang="ts">
	import Picker from '#lib/components/Picker.svelte';
	import Check from '@lucide/svelte/icons/check';
	import QRCode from 'qrcode';
	import { ApiError, post } from '#lib/api.ts';
	import { fieldMessage, message } from '#lib/messages.ts';
	import { loadProfile, profile } from '#lib/profile.svelte.ts';
	import type { TOTPSetup } from '#lib/types.ts';

	const totpOn = $derived(profile.data?.totp_enabled ?? false);
	const code = (s: string) => s.replace(/\s/g, '');

	// Change password.
	let current = $state('');
	let next = $state('');
	let repeat = $state('');
	let pwCode = $state('');
	let pwBusy = $state(false);
	let pwError = $state('');
	let pwFields = $state<Record<string, string>>({});
	let pwDone = $state(false);

	async function changePassword(e: SubmitEvent) {
		e.preventDefault();
		pwError = '';
		pwFields = {};
		pwDone = false;
		if (next !== repeat) {
			pwFields = { repeat: 'Lozinke se ne poklapaju.' };
			return;
		}

		pwBusy = true;
		try {
			await post('/auth/password', {
				current_password: current,
				new_password: next,
				totp_code: totpOn ? code(pwCode) : undefined
			});
			current = next = repeat = pwCode = '';
			pwDone = true;
		} catch (err) {
			pwError = message(err);
			if (err instanceof ApiError) pwFields = err.fields;
		} finally {
			pwBusy = false;
		}
	}

	// Two-factor: setup shows a QR code and the secret until a code confirms it.
	let algorithm = $state<'SHA1' | 'SHA256'>('SHA1');
	let setup = $state<(TOTPSetup & { qr: string }) | null>(null);
	let setupCode = $state('');
	let offPassword = $state('');
	let offCode = $state('');
	let tfBusy = $state(false);
	let tfError = $state('');
	let tfNote = $state('');

	async function startSetup() {
		tfBusy = true;
		tfError = tfNote = '';
		try {
			const { data } = await post<TOTPSetup>('/auth/totp/setup', { algorithm });
			const qr = await QRCode.toDataURL(data.otpauth_uri, { margin: 1, width: 220, errorCorrectionLevel: 'M' });
			setup = { ...data, qr };
		} catch (err) {
			tfError = message(err);
		} finally {
			tfBusy = false;
		}
	}

	async function confirmSetup(e: SubmitEvent) {
		e.preventDefault();
		if (!setup) return;
		tfBusy = true;
		tfError = '';
		try {
			await post('/auth/totp/confirm', { secret: setup.secret, algorithm: setup.algorithm, code: code(setupCode) });
			setup = null;
			setupCode = '';
			tfNote = 'Dvostepena prijava je uključena. Ostali uređaji su odjavljeni.';
			await loadProfile();
		} catch (err) {
			tfError = message(err);
		} finally {
			tfBusy = false;
		}
	}

	async function disable(e: SubmitEvent) {
		e.preventDefault();
		tfBusy = true;
		tfError = '';
		try {
			await post('/auth/totp/disable', { password: offPassword, code: code(offCode) });
			offPassword = offCode = '';
			tfNote = 'Dvostepena prijava je isključena. Ostali uređaji su odjavljeni.';
			await loadProfile();
		} catch (err) {
			tfError = message(err);
		} finally {
			tfBusy = false;
		}
	}

	// The key is shown in groups of four for reading; copies are exact.
	const grouped = (s: string) => s.replace(/(.{4})/g, '$1 ').trim();

	let copied = $state<'key' | 'uri' | 'failed' | null>(null);
	let copiedTimer: ReturnType<typeof setTimeout> | undefined;

	async function copy(what: 'key' | 'uri') {
		if (!setup) return;
		clearTimeout(copiedTimer);
		try {
			await navigator.clipboard.writeText(what === 'key' ? setup.secret.replace(/\s/g, '') : setup.otpauth_uri);
			copied = what;
		} catch {
			copied = 'failed';
		}

		copiedTimer = setTimeout(() => (copied = null), 2500);
	}
</script>

<section class="card stack" id="bezbednost" aria-labelledby="bezbednost-title">
	<h2 id="bezbednost-title">Bezbednost</h2>

	<form class="stack" onsubmit={changePassword}>
		<h3>Promena lozinke</h3>
		{#if pwError}<div class="alert" role="alert">{pwError}</div>{/if}
		{#if pwDone}<div class="notice" role="status">Lozinka je promenjena. Ostali uređaji su odjavljeni.</div>{/if}
		<label class="field">
			<span>Trenutna lozinka</span>
			<input type="password" bind:value={current} autocomplete="current-password" required />
		</label>
		<div class="two">
			<label class="field">
				<span>Nova lozinka</span>
				<input type="password" bind:value={next} autocomplete="new-password" minlength="8" maxlength="1024" required />
				{#if pwFields.new_password}<small class="error">{fieldMessage(pwFields.new_password)}</small>{/if}
			</label>
			<label class="field">
				<span>Ponovite novu lozinku</span>
				<input type="password" bind:value={repeat} autocomplete="new-password" required />
				{#if pwFields.repeat}<small class="error">{pwFields.repeat}</small>{/if}
			</label>
		</div>
		{#if totpOn}
			<label class="field">
				<span>Kod iz aplikacije za autentifikaciju</span>
				<input class="otp" bind:value={pwCode} inputmode="numeric" autocomplete="one-time-code" maxlength="8" required />
			</label>
		{/if}
		<div><button class="btn primary" disabled={pwBusy}>{#if pwBusy}<span class="spinner"></span>{/if} Promeni lozinku</button></div>
	</form>

	<div class="stack divider">
		<div class="spread">
			<h3>Dvostepena prijava</h3>
			<span class="badge" class:on={totpOn}>{totpOn ? 'Uključena' : 'Isključena'}</span>
		</div>
		<p class="small muted">
			Pri prijavi se, pored lozinke, traži i kod iz aplikacije za autentifikaciju (npr. Google Authenticator, Aegis ili
			1Password).
		</p>
		{#if tfError}<div class="alert" role="alert">{tfError}</div>{/if}
		{#if tfNote}<div class="notice" role="status">{tfNote}</div>{/if}

		{#if !profile.data}
			<p class="muted"><span class="spinner"></span> Učitavanje…</p>
		{:else if totpOn}
			<form class="stack" onsubmit={disable}>
				<div class="two">
					<label class="field">
						<span>Lozinka</span>
						<input type="password" bind:value={offPassword} autocomplete="current-password" required />
					</label>
					<label class="field">
						<span>Kod</span>
						<input class="otp" bind:value={offCode} inputmode="numeric" autocomplete="one-time-code" maxlength="8" required />
					</label>
				</div>
				<div><button class="btn danger" disabled={tfBusy}>Isključi dvostepenu prijavu</button></div>
			</form>
		{:else if setup}
			<form class="stack" onsubmit={confirmSetup}>
				<ol class="steps small">
					<li>Skenirajte QR kod aplikacijom za autentifikaciju ili unesite ključ ručno.</li>
					<li>Unesite šestocifreni kod koji aplikacija prikaže.</li>
				</ol>
				<div class="qr">
					<img src={setup.qr} alt="QR kod za aplikaciju za autentifikaciju" width="220" height="220" />
					<div>
						<div class="small muted">Ključ ({setup.algorithm})</div>
						<code class="secret">{grouped(setup.secret)}</code>
						<div class="row copies">
							<button type="button" class="btn small" onclick={() => copy('key')}>
								{#if copied === 'key'}<Check size={16} aria-hidden="true" />{/if}
								{copied === 'key' ? 'Ključ kopiran' : 'Kopiraj ključ'}
							</button>
							<button type="button" class="btn small" onclick={() => copy('uri')}>
								{#if copied === 'uri'}<Check size={16} aria-hidden="true" />{/if}
								{copied === 'uri' ? 'Link kopiran' : 'Kopiraj otpauth:// link'}
							</button>
						</div>
						{#if copied === 'failed'}
							<p class="small error">Kopiranje nije uspelo; označite ključ i kopirajte ga ručno.</p>
						{/if}
					</div>
				</div>
				<!-- The API's warning is English; it is only sent for SHA-256. -->
				{#if setup.warning}
					<div class="notice">
						SHA-256 koristite samo ako ste sigurni da ga vaša aplikacija za autentifikaciju podržava; u suprotnom kodovi
						neće raditi.
					</div>
				{/if}
				<label class="field">
					<span>Kod</span>
					<input class="otp" bind:value={setupCode} inputmode="numeric" autocomplete="one-time-code" maxlength="8" required />
				</label>
				<div class="row">
					<button class="btn primary" disabled={tfBusy}>{#if tfBusy}<span class="spinner"></span>{/if} Uključi</button>
					<button type="button" class="btn ghost" onclick={() => (setup = null)}>Otkaži</button>
				</div>
			</form>
		{:else}
			<div class="row">
				<label class="field algo">
					<span>Algoritam</span>
					<Picker
						title="Algoritam"
						bind:value={algorithm}
						options={[
							{ value: 'SHA1', label: 'SHA-1 (podržavaju sve aplikacije)' },
							{ value: 'SHA256', label: 'SHA-256' }
						]}
					/>
				</label>
			</div>
			<div><button class="btn" disabled={tfBusy} onclick={startSetup}>Podesi dvostepenu prijavu</button></div>
		{/if}
	</div>
</section>

<style>
	/* :where() keeps the reset below .stack's spacing between blocks. */
	:where(h2, h3) {
		margin: 0;
	}

	h3 {
		font-size: 1rem;
		font-weight: 600;
	}

	.divider {
		padding-top: var(--space);
		border-top: 1px solid var(--border);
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

	.badge.on {
		background: var(--accent-soft);
		color: var(--accent-strong);
	}

	.steps {
		margin: 0;
		padding-left: 1.2em;
	}

	.qr {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 16px;
	}

	.qr img {
		border-radius: var(--radius-sm);
		background: #fff;
	}

	.secret {
		display: block;
		margin-top: 4px;
		font-size: 1rem;
		letter-spacing: 0.08em;
		word-break: break-all;
	}

	.copies {
		margin-top: 8px;
		flex-wrap: wrap;
	}

	.algo {
		max-width: 320px;
	}

	@media (max-width: 720px) {
		.two {
			grid-template-columns: 1fr;
		}
	}
</style>
