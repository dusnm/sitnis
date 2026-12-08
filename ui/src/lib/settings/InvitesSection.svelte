<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import { ask } from '#lib/dialog.svelte.ts';
	import { del, get, post } from '#lib/api.ts';
	import { date } from '#lib/format.ts';
	import { inviteLink } from '#lib/invites.ts';
	import { message } from '#lib/messages.ts';
	import { loadProfile } from '#lib/profile.svelte.ts';
	import type { CreatedInvite, InviteList, RegistrationInvite } from '#lib/types.ts';

	let list = $state<InviteList | null>(null);
	// The new invite's link and code, shown only until closed.
	let created = $state<{ link: string; code: string } | null>(null);
	let copied = $state<'link' | 'code' | null>(null);
	let menuOpen = $state(false);
	let menu = $state<HTMLElement>();
	let busy = $state<string | null>(null);
	let error = $state('');

	const canShare = typeof navigator !== 'undefined' && typeof navigator.share === 'function';

	async function load() {
		try {
			list = (await get<InviteList>('/invites')).data;
		} catch (err) {
			error = message(err);
		}
	}

	load();

	async function create() {
		busy = 'create';
		error = '';
		copied = null;
		try {
			const { data } = await post<CreatedInvite>('/invites');
			created = { link: inviteLink(data.path, location.origin), code: data.code };
			await load();
			loadProfile().catch(() => {});
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	// Copies the link, or just the code for someone registering by hand
	// from the login page.
	async function copy(what: 'link' | 'code') {
		menuOpen = false;
		if (!created) return;
		try {
			await navigator.clipboard.writeText(created[what]);
			copied = what;
		} catch {
			copied = null;
		}
	}

	// The copy menu closes on a click outside it and on Escape.
	function outside(e: PointerEvent) {
		if (menuOpen && menu && !menu.contains(e.target as Node)) menuOpen = false;
	}

	function escape(e: KeyboardEvent) {
		if (menuOpen && e.key === 'Escape') menuOpen = false;
	}

	async function share() {
		if (!created) return;
		await navigator.share({ title: 'Pozivnica za Sitniš', text: 'Pozivam te da koristiš Sitniš:', url: created.link }).catch(() => {});
	}

	async function revoke(i: RegistrationInvite) {
		const ok = await ask({
			title: 'Opozvati ovu pozivnicu?',
			message: 'Link prestaje da važi, a pozivnica vam se vraća.',
			confirm: 'Opozovi',
			danger: true
		});
		if (!ok) return;
		busy = i.id;
		error = '';
		try {
			await del(`/invites/${i.id}`);
			await load();
			loadProfile().catch(() => {});
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	const status = (i: RegistrationInvite) =>
		i.status === 'used'
			? `Iskoristio/la ${i.used_by || 'bivši korisnik'} · ${date(i.used_at!)}`
			: i.status === 'revoked'
				? 'Opozvana'
				: 'Neiskorišćena';
</script>

<svelte:window onpointerdown={outside} onkeydown={escape} />

<section class="card stack" id="pozivnice" aria-labelledby="pozivnice-title">
	<div class="spread">
		<h2 id="pozivnice-title">Pozivnice</h2>
		{#if list}<span class="small muted">Preostalo {list.left} od {list.limit}</span>{/if}
	</div>
	<p class="small muted">
		Nalog se otvara samo uz pozivnicu. Svaka pozivnica važi za jednu osobu; opozvana neiskorišćena pozivnica vam se vraća.
	</p>

	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	{#if created}
		<div class="created stack">
			<div class="small">Link za pozivnicu (prikazuje se samo sada):</div>
			<input class="link" readonly value={created.link} onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
			<div class="row">
				<div class="copy" bind:this={menu}>
					<div class="split" role="group" aria-label="Kopiraj pozivnicu">
						<button class="btn small" onclick={() => copy('link')}>
							{#if copied === 'link' || copied === 'code'}<Check size={16} aria-hidden="true" />{/if}
							{copied === 'link' ? 'Link kopiran' : copied === 'code' ? 'Kod kopiran' : 'Kopiraj link'}
						</button>
						<button
							class="btn small more"
							aria-haspopup="menu"
							aria-expanded={menuOpen}
							aria-label="Još načina za kopiranje"
							onclick={() => (menuOpen = !menuOpen)}
						>
							<ChevronDown size={16} aria-hidden="true" />
						</button>
					</div>
					{#if menuOpen}
						<div class="menu card" role="menu">
							<button class="btn ghost small" role="menuitem" onclick={() => copy('link')}>Kopiraj link</button>
							<button class="btn ghost small" role="menuitem" onclick={() => copy('code')}>
								<span>Kopiraj samo kod <code>{created.code}</code></span>
							</button>
							<div class="small muted hint">Kod se unosi pri registraciji, preko „Registrujte se“ na stranici za prijavu.</div>
						</div>
					{/if}
				</div>
				{#if canShare}<button class="btn small" onclick={share}>Podeli</button>{/if}
				<button class="btn small ghost" onclick={() => (created = null)}>Zatvori</button>
			</div>
		</div>
	{/if}

	<div>
		<button class="btn primary" disabled={!list || list.left === 0 || busy === 'create'} onclick={create}>
			{#if busy === 'create'}<span class="spinner"></span>{/if}
			Napravi pozivnicu
		</button>
	</div>

	{#if list?.invites.length}
		<ul class="list invites">
			{#each list.invites as i (i.id)}
				<li class="invite" class:dim={i.status === 'revoked'}>
					<span class="what">
						<span>{status(i)}</span>
						<span class="small muted">napravljena {date(i.created_at)}</span>
					</span>
					{#if i.status === 'unused'}
						<button class="btn small ghost danger" disabled={busy === i.id} onclick={() => revoke(i)}>Opozovi</button>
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

	.created {
		padding: 12px;
		border-radius: var(--radius-sm);
		background: var(--accent-soft);
	}

	.created > * + * {
		margin-top: 8px;
	}

	.link {
		width: 100%;
		font-family: ui-monospace, monospace;
		font-size: 0.85rem;
	}

	.copy {
		position: relative;
	}

	.split {
		display: flex;
	}

	.split .btn:first-child {
		border-top-right-radius: 0;
		border-bottom-right-radius: 0;
		white-space: nowrap;
	}

	.split .more {
		border-top-left-radius: 0;
		border-bottom-left-radius: 0;
		border-left-width: 0;
		padding: 0 8px;
	}

	.menu {
		position: absolute;
		left: 0;
		top: calc(100% + 6px);
		z-index: 20;
		width: min(320px, calc(100vw - 64px));
		padding: 6px;
		display: grid;
		gap: 2px;
	}

	.menu .btn {
		justify-content: flex-start;
		width: 100%;
		padding: 0 12px 0 8px;
		white-space: nowrap;
	}

	.menu .btn:hover,
	.menu .btn:focus-visible {
		background: var(--surface-2);
		outline: none;
	}

	.menu code {
		margin-left: 6px;
		font-size: 0.8rem;
		opacity: 0.75;
	}

	.menu .btn > span {
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.hint {
		padding: 6px 8px 4px;
	}

	.invites {
		margin: 0;
	}

	.invite {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 10px 0;
	}

	.invite.dim {
		opacity: 0.6;
	}

	.what {
		flex: 1;
		display: grid;
	}
</style>
