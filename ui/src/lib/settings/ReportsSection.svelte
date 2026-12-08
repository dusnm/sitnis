<script lang="ts">
	import { put } from '#lib/api.ts';
	import Toggle from '#lib/components/Toggle.svelte';
	import { disablePush, enablePush, PushDenied, pushStatus, pushSupported } from '#lib/inbox.svelte.ts';
	import { message } from '#lib/messages.ts';
	import { profile, setProfile } from '#lib/profile.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Profile, PushStatus, ReportScope } from '#lib/types.ts';

	let push = $state<PushStatus | null>(null);
	let busy = $state('');
	let error = $state('');
	let pushError = $state('');
	const supported = pushSupported();
	const shared = $derived((session.household?.members.length ?? 0) > 1);

	$effect(() => {
		pushStatus()
			.then((p) => (push = p))
			.catch(() => (push = null));
	});

	async function setScope(scope: ReportScope) {
		if (!profile.data || profile.data.report_scope === scope) return;
		busy = 'scope';
		error = '';
		try {
			const { data } = await put<Profile>('/profile', { display_name: profile.data.display_name, report_scope: scope });
			setProfile(data);
		} catch (err) {
			error = message(err);
		} finally {
			busy = '';
		}
	}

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
			busy = '';
		}
	}
</script>

<section class="card stack" id="izvestaji" aria-labelledby="izvestaji-title">
	<h2 id="izvestaji-title">Mesečni izveštaj</h2>
	<p class="small muted">
		Prvog u mesecu Sitniš napravi PDF sa svim troškovima iz prethodnog meseca, račun po račun, i javi vam u obaveštenjima.
	</p>

	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	<fieldset class="stack" disabled={busy === 'scope' || !profile.data}>
		<legend>Izveštaj obuhvata</legend>
		<label class="choice">
			<input
				type="radio"
				name="report-scope"
				value="household"
				checked={profile.data?.report_scope !== 'own'}
				onchange={() => setScope('household')}
			/>
			<span>
				Celo domaćinstvo
				<span class="small muted">{shared ? 'Troškovi svih članova, sa zbirom po članu.' : 'Svi troškovi domaćinstva.'}</span>
			</span>
		</label>
		<label class="choice">
			<input
				type="radio"
				name="report-scope"
				value="own"
				checked={profile.data?.report_scope === 'own'}
				onchange={() => setScope('own')}
			/>
			<span>
				Samo moji troškovi
				<span class="small muted">Samo ono što ste vi dodali.</span>
			</span>
		</label>
		<p class="small muted">Važi od sledećeg izveštaja; već napravljeni ostaju kakvi jesu.</p>
	</fieldset>

	<div class="stack">
		<h3>Obaveštenja na ovom uređaju</h3>
		{#if !supported}
			<p class="small muted">
				Ovaj pregledač ne prima obaveštenja. Na iPhoneu stižu kada je Sitniš instaliran na početni ekran (iOS 16.4 ili noviji).
			</p>
		{:else if push && !push.enabled}
			<p class="small muted">Server nije podešen za obaveštenja na uređaju; izveštaji stižu samo u obaveštenja u aplikaciji.</p>
		{:else if push}
			<div class="kind">
				<div class="text">
					<span id="izvestaji-push">Javi kada je izveštaj spreman</span>
					<span class="small muted" id="izvestaji-push-help">Telefon ili računar javlja i kada je Sitniš zatvoren.</span>
				</div>
				<Toggle
					checked={push.subscribed}
					labelledby="izvestaji-push"
					describedby="izvestaji-push-help"
					busy={busy === 'push'}
					onchange={togglePush}
				/>
			</div>
			{#if pushError}<div class="alert" role="alert">{pushError}</div>{/if}
		{/if}
	</div>

	<p class="small muted">Svi dosadašnji izveštaji su pod vašim imenom, u <a href="/reports">Izveštaji</a>.</p>
</section>

<style>
	/* :where() keeps the reset below .stack's spacing between blocks. */
	:where(h2, h3, p) {
		margin: 0;
	}

	h3 {
		font-size: 1rem;
	}

	/* Side and bottom margins only: the card's stack spaces it from above. */
	fieldset {
		border: 0;
		margin-inline: 0;
		margin-bottom: 0;
		padding: 0;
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

	legend {
		font-weight: 600;
		padding: 0;
		margin-bottom: 8px;
	}

	.choice {
		display: flex;
		gap: 10px;
		align-items: flex-start;
		cursor: pointer;
	}

	/* Not the text fields' box (app.css styles every input). */
	.choice input {
		flex: none;
		width: 18px;
		height: 18px;
		min-height: 0;
		margin: 3px 0 0;
		padding: 0;
		accent-color: var(--accent);
	}

	.choice > span {
		display: grid;
		gap: 2px;
	}

</style>
