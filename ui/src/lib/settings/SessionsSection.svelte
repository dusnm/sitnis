<script lang="ts">
	import Laptop from '@lucide/svelte/icons/laptop';
	import Smartphone from '@lucide/svelte/icons/smartphone';
	import { ask } from '#lib/dialog.svelte.ts';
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
		const ok = await ask({
			title: `Odjaviti uređaj „${deviceLabel(s.client)}“?`,
			message: 'Na tom uređaju ćete morati ponovo da se prijavite.',
			confirm: 'Odjavi',
			danger: true
		});
		if (!ok) return;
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
		const ok = await ask({
			title: 'Odjaviti sve ostale uređaje?',
			message: 'Ovaj uređaj ostaje prijavljen; na ostalima ćete morati ponovo da se prijavite.',
			confirm: 'Odjavi ostale',
			danger: true
		});
		if (!ok) return;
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

	const icon = (device?: string) => (device === 'phone' || device === 'tablet' ? Smartphone : Laptop);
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
				{@const Device = icon(s.client.device)}
				<li class="session">
					<span class="device" aria-hidden="true"><Device size={22} /></span>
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
	/* :where() keeps the reset below .stack's spacing between blocks. */
	:where(h2) {
		margin: 0;
	}

	/* Sessions. */
	.session {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 10px 0;
	}

	.device {
		display: inline-flex;
		color: var(--muted);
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
