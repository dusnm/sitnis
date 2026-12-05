<script lang="ts">
	import { put } from '#lib/api.ts';
	import {
		disablePush,
		downloadReport,
		enablePush,
		listReports,
		PushDenied,
		pushStatus,
		pushSupported,
		reportMonth
	} from '#lib/inbox.svelte.ts';
	import { message } from '#lib/messages.ts';
	import { profile, setProfile } from '#lib/profile.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { MonthlyReport, Profile, PushStatus, ReportScope } from '#lib/types.ts';

	let reports = $state<MonthlyReport[]>([]);
	let push = $state<PushStatus | null>(null);
	let busy = $state('');
	let error = $state('');
	let pushError = $state('');
	const supported = pushSupported();
	const shared = $derived((session.household?.members.length ?? 0) > 1);

	$effect(() => {
		listReports()
			.then((l) => (reports = l))
			.catch((err) => (error = message(err)));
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

	async function download(r: MonthlyReport) {
		busy = `pdf:${r.id}`;
		error = '';
		try {
			await downloadReport(r);
		} catch (err) {
			error = message(err);
		} finally {
			busy = '';
		}
	}
</script>

<section class="card stack" id="izvestaji" aria-labelledby="izvestaji-title">
	<h2 id="izvestaji-title">Mesečni izveštaj</h2>
	<p class="muted">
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
			<p class="small muted">
				{push.subscribed
					? 'Uključeno: kada izveštaj bude spreman, stiže obaveštenje i kada je Sitniš zatvoren.'
					: 'Neka telefon ili računar javi kada je izveštaj spreman, i kada je Sitniš zatvoren.'}
			</p>
			{#if pushError}<div class="alert" role="alert">{pushError}</div>{/if}
			<div>
				<button class="btn" class:primary={!push.subscribed} disabled={busy === 'push'} onclick={togglePush}>
					{#if busy === 'push'}<span class="spinner"></span>{/if}
					{push.subscribed ? 'Isključi obaveštenja' : 'Uključi obaveštenja'}
				</button>
			</div>
		{/if}
	</div>

	{#if reports.length}
		<div class="stack">
			<h3>Dosadašnji izveštaji</h3>
			<ul class="list">
				{#each reports as r (r.id)}
					<li class="report">
						<span>
							{reportMonth(r)}
							{#if r.scope === 'own'}<span class="small muted">· samo vaši troškovi</span>{/if}
						</span>
						<button class="btn small ghost" disabled={busy === `pdf:${r.id}`} onclick={() => download(r)}>
							{#if busy === `pdf:${r.id}`}<span class="spinner"></span>{/if}
							Preuzmi PDF
						</button>
					</li>
				{/each}
			</ul>
		</div>
	{/if}
</section>

<style>
	h2,
	h3,
	p {
		margin: 0;
	}

	h3 {
		font-size: 1rem;
	}

	fieldset {
		border: 0;
		margin: 0;
		padding: 0;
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

	.report {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
	}
</style>
