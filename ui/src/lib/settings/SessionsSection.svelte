<script lang="ts">
	import { del, get } from '#lib/api.ts';
	import { dateTime, deviceLabel } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import type { SessionInfo } from '#lib/types.ts';

	let sessions = $state<SessionInfo[] | null>(null);
	let error = $state('');
	let busy = $state<string | null>(null);

	async function loadSessions() {
		try {
			const { data } = await get<SessionInfo[]>('/auth/sessions');
			// This device first, then by expiry (the most recently active last
			// to expire).
			sessions = data.toSorted((a, b) => Number(b.current) - Number(a.current) || b.expires_at.localeCompare(a.expires_at));
		} catch (err) {
			error = message(err);
		}
	}

	loadSessions();

	async function revoke(s: SessionInfo) {
		if (!confirm(`Odjaviti uređaj „${deviceLabel(s.client)}“?`)) return;
		busy = s.id;
		error = '';
		try {
			await del(`/auth/sessions/${s.id}`);
			sessions = sessions?.filter((x) => x.id !== s.id) ?? null;
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	async function revokeOthers() {
		if (!confirm('Odjaviti sve ostale uređaje? Ovaj uređaj ostaje prijavljen.')) return;
		busy = 'others';
		error = '';
		try {
			await del('/auth/sessions');
			sessions = sessions?.filter((x) => x.current) ?? null;
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	const icon = (device?: string) => (device === 'phone' || device === 'tablet' ? '📱' : '💻');
	const others = $derived(sessions?.filter((s) => !s.current).length ?? 0);
</script>

<section class="card stack" id="sesije" aria-labelledby="sesije-title">
	<div class="spread">
		<h2 id="sesije-title">Sesije</h2>
		{#if others > 0}
			<button class="btn small danger" disabled={busy === 'others'} onclick={revokeOthers}>
				Odjavi sve ostale uređaje
			</button>
		{/if}
	</div>
	<p class="small muted">Uređaji na kojima ste prijavljeni. Odjavljen uređaj odmah gubi pristup.</p>

	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	{#if !sessions}
		{#if !error}<p class="muted"><span class="spinner"></span> Učitavanje…</p>{/if}
	{:else}
		<ul class="list sessions">
			{#each sessions as s (s.id)}
				<li class="session">
					<span class="device" aria-hidden="true">{icon(s.client.device)}</span>
					<span class="what">
						<strong>{deviceLabel(s.client)}</strong>
						{#if s.current}<span class="badge">Ovaj uređaj</span>{/if}
						<span class="small muted">
							{#if s.ip}{s.ip}&nbsp;·{' '}{/if}ističe {dateTime(s.expires_at)}
						</span>
					</span>
					{#if !s.current}
						<button class="btn small ghost danger" disabled={busy === s.id} onclick={() => revoke(s)}>Odjavi</button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	h2 {
		margin: 0;
	}

	/* Sessions. */
	.sessions {
		margin: 0;
	}

	.session {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 10px 0;
	}

	.device {
		font-size: 1.4rem;
	}

	.what {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 2px 8px;
	}

	.what .small {
		flex-basis: 100%;
	}
</style>
