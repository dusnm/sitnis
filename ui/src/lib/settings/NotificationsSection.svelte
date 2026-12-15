<script lang="ts">
	import { setAppNotifications, setEmailNotifications } from '#lib/api.ts';
	import Toggle from '#lib/components/Toggle.svelte';
	import { appNotificationKinds, notificationKinds } from '#lib/email.ts';
	import { isDesktop } from '#lib/desktop.ts';
	import { desktopNotifications, setDesktopNotifications } from '#lib/desktopNotify.svelte.ts';
	import { disablePush, enablePush, PushDenied, pushStatus, pushSupported } from '#lib/inbox.svelte.ts';
	import { message } from '#lib/messages.ts';
	import { profile, setProfile } from '#lib/profile.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { AppNotifications, EmailNotifications, PushStatus } from '#lib/types.ts';

	// Notification emails only go when the server sends mail.
	const mailOn = $derived(session.me?.email_required ?? false);
	let busy = $state<keyof EmailNotifications | `app:${keyof AppNotifications}` | 'push' | null>(null);
	let error = $state('');
	let appError = $state('');

	// Push: this browser's subscription to the inbox's notifications.
	let push = $state<PushStatus | null>(null);
	let pushError = $state('');
	const supported = pushSupported();

	$effect(() => {
		pushStatus()
			.then((p) => (push = p))
			.catch(() => (push = null));
	});

	async function togglePush() {
		if (!push?.public_key) return;
		busy = 'push';
		pushError = '';
		try {
			if (push.subscribed) await disablePush();
			else await enablePush(push.public_key);
			push = await pushStatus();
		} catch (err) {
			pushError = err instanceof PushDenied ? err.message : message(err);
		} finally {
			busy = null;
		}
	}

	// Each in-app switch saves at once, like the email ones below.
	async function setApp(key: keyof AppNotifications, on: boolean) {
		const p = profile.data;
		if (!p || p.app_notifications?.[key] === on) return;
		busy = `app:${key}`;
		appError = '';
		try {
			setProfile(await setAppNotifications(p.display_name, { [key]: on }));
		} catch (err) {
			appError = message(err);
		} finally {
			busy = null;
		}
	}

	// Each email switch saves at once; only its own setting is sent.
	async function set(key: keyof EmailNotifications, on: boolean) {
		const p = profile.data;
		if (!p || p.email_notifications?.[key] === on) return;
		busy = key;
		error = '';
		try {
			setProfile(await setEmailNotifications(p.display_name, { [key]: on }));
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}
</script>

<section class="card stack" id="obavestenja" aria-labelledby="obavestenja-title">
	<h2 id="obavestenja-title">Obaveštenja</h2>

	<div class="part stack">
		<h3>Na ovom uređaju</h3>
		{#if isDesktop && desktopNotifications.supported}
			<div class="kind">
				<div class="text">
					<span id="obavestenja-racunar">Obaveštenja na računaru</span>
					<span class="small muted" id="obavestenja-racunar-help">
						Računar javlja sve što stigne u aplikaciju dok je Sitniš otvoren, i kada je prozor u pozadini.
					</span>
				</div>
				<Toggle
					checked={desktopNotifications.enabled}
					labelledby="obavestenja-racunar"
					describedby="obavestenja-racunar-help"
					disabled={busy !== null}
					onchange={setDesktopNotifications}
				/>
			</div>
		{:else if isDesktop}
			<p class="small muted">U aplikaciji za računar obaveštenja stižu u Sanduče.</p>
		{:else if !supported}
			<p class="small muted">
				Ovaj pregledač ne prima obaveštenja. Na iPhoneu stižu kada je Sitniš instaliran na početni ekran (iOS 16.4 ili noviji).
			</p>
		{:else if push && !push.enabled}
			<p class="small muted">Server nije podešen za obaveštenja na uređaju; stižu samo u aplikaciju.</p>
		{:else if push}
			<div class="kind">
				<div class="text">
					<span id="obavestenja-push">Obaveštenja na uređaju</span>
					<span class="small muted" id="obavestenja-push-help">
						Telefon ili računar javlja sve što stigne u aplikaciju, i kada je Sitniš zatvoren.
					</span>
				</div>
				<Toggle
					checked={push.subscribed}
					labelledby="obavestenja-push"
					describedby="obavestenja-push-help"
					busy={busy === 'push'}
					disabled={busy !== null && busy !== 'push'}
					onchange={togglePush}
				/>
			</div>
			{#if pushError}<div class="alert" role="alert">{pushError}</div>{/if}
		{/if}
	</div>

	<div class="part stack">
		<h3>U aplikaciji</h3>
		<p class="small muted">
			Šta stiže u <a href="/inbox">Obaveštenja</a>; uređaji iznad javljaju samo ono što je ovde uključeno. Uvek stižu
			obaveštenja kada su vaši podaci spremni za preuzimanje i kada se Sitniš ažurira na novu verziju.
		</p>

		{#if appError}<div class="alert" role="alert">{appError}</div>{/if}

		<ul class="list">
			{#each appNotificationKinds as k (k.key)}
				{@const on = profile.data?.app_notifications?.[k.key] ?? false}
				<li class="kind">
					<div class="text">
						<span id={`obavestenja-app-${k.key}`}>{k.label}</span>
						<span class="small muted" id={`obavestenja-app-${k.key}-help`}>{k.help}</span>
					</div>
					<Toggle
						checked={on}
						labelledby={`obavestenja-app-${k.key}`}
						describedby={`obavestenja-app-${k.key}-help`}
						busy={busy === `app:${k.key}`}
						disabled={!profile.data || busy !== null}
						onchange={(v) => setApp(k.key, v)}
					/>
				</li>
			{/each}
		</ul>
	</div>

	<div class="part stack">
		<h3>E-poštom</h3>
		<p class="small muted">
			Šta vam Sitniš šalje na
			{#if profile.data}<strong>{profile.data.email}</strong>{:else}vašu adresu{/if}. Poruke potrebne za nalog (potvrda
			adrese, zaboravljena lozinka) stižu uvek.
		</p>

		{#if !mailOn}<div class="notice">Slanje pošte nije podešeno na serveru.</div>{/if}
		{#if error}<div class="alert" role="alert">{error}</div>{/if}

		<ul class="list">
			{#each notificationKinds as k (k.key)}
				{@const on = profile.data?.email_notifications?.[k.key] ?? false}
				<li class="kind">
					<div class="text">
						<span id={`obavestenja-${k.key}`}>{k.label}</span>
						<span class="small muted" id={`obavestenja-${k.key}-help`}>{k.help}</span>
					</div>
					<Toggle
						checked={on}
						labelledby={`obavestenja-${k.key}`}
						describedby={`obavestenja-${k.key}-help`}
						busy={busy === k.key}
						disabled={!mailOn || !profile.data || busy !== null}
						onchange={(v) => set(k.key, v)}
					/>
				</li>
			{/each}
		</ul>
	</div>
</section>

<style>
	/* :where() keeps the reset below .stack's spacing between blocks. */
	:where(h2, h3, p) {
		margin: 0;
	}

	h3 {
		font-size: 1rem;
	}

	/* The three channels, divided by a line. */
	.part + .part {
		border-top: 1px solid var(--border);
		padding-top: 16px;
	}

	.list .kind {
		padding: 12px 0;
	}

	.list .kind:last-child {
		padding-bottom: 0;
	}

	.kind {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
	}

	.text {
		display: grid;
		gap: 2px;
		min-width: 0;
	}
</style>
