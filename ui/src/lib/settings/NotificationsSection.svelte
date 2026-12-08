<script lang="ts">
	import { setEmailNotifications } from '#lib/api.ts';
	import Toggle from '#lib/components/Toggle.svelte';
	import { notificationKinds } from '#lib/email.ts';
	import { message } from '#lib/messages.ts';
	import { profile, setProfile } from '#lib/profile.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { EmailNotifications } from '#lib/types.ts';

	// Notification emails only go when the server sends mail.
	const mailOn = $derived(session.me?.email_required ?? false);
	let busy = $state<keyof EmailNotifications | null>(null);
	let error = $state('');

	// Each switch saves at once; only its own setting is sent.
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
	<h2 id="obavestenja-title">Obaveštenja e-poštom</h2>
	<p class="small muted">
		Šta vam Sitniš šalje na
		{#if profile.data}<strong>{profile.data.email}</strong>{:else}vašu adresu{/if}. Poruke potrebne za nalog (potvrda adrese,
		zaboravljena lozinka) stižu uvek.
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
</section>

<style>
	/* :where() keeps the reset below .stack's spacing between blocks. */
	:where(h2, p) {
		margin: 0;
	}

	.kind {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding: 12px 0;
	}

	.kind:last-child {
		padding-bottom: 0;
	}

	.text {
		display: grid;
		gap: 2px;
		min-width: 0;
	}

</style>
