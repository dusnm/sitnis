<script lang="ts">
	import Monitor from '@lucide/svelte/icons/monitor';
	import Moon from '@lucide/svelte/icons/moon';
	import Sun from '@lucide/svelte/icons/sun';
	import PhoneBarPicker from './PhoneBarPicker.svelte';
	import { ACCENTS, FONT_SIZES, MAX_FONT, MIN_FONT, THEMES, type ColorMode } from '#lib/prefs.ts';
	import { saving, settings, update } from '#lib/settings.svelte.ts';
	import { put } from '#lib/api.ts';
	import { message } from '#lib/messages.ts';
	import { profile, setProfile } from '#lib/profile.svelte.ts';
	import type { Profile } from '#lib/types.ts';
	import { currencyName, DISPLAY_CURRENCIES } from '#lib/format.ts';
	import { hasRate, rates } from '#lib/rates.svelte.ts';
	const modes: { mode: ColorMode; label: string }[] = [
		{ mode: 'dark', label: 'Tamni' },
		{ mode: 'light', label: 'Svetli' },
		{ mode: 'system', label: 'Sistemski' }
	];

	const status = $derived(
		{
			idle: '',
			saving: 'Čuvam…',
			saved: 'Sačuvano',
			error: 'Čuvanje nije uspelo; podešavanja važe na ovom uređaju.'
		}[saving.status]
	);

	// Arrow keys move the selection within the swatches, as in a radio group.
	function swatchKey(e: KeyboardEvent, i: number) {
		const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
		if (!step) return;
		e.preventDefault();
		const next = ACCENTS[(i + step + ACCENTS.length) % ACCENTS.length];
		update({ accent: next.name });
		(e.currentTarget as HTMLElement).parentElement?.querySelector<HTMLElement>(`[data-accent="${next.name}"]`)?.focus();
	}

	// The same for the themes.
	function themeKey(e: KeyboardEvent, i: number) {
		const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
		if (!step) return;
		e.preventDefault();
		const next = THEMES[(i + step + THEMES.length) % THEMES.length];
		update({ theme: next.name });
		(e.currentTarget as HTMLElement).parentElement?.querySelector<HTMLElement>(`[data-theme="${next.name}"]`)?.focus();
	}

	// The display currency belongs to the account, not the device.
	const chosen = $derived(profile.data?.currency ?? 'RSD');
	// Without a rate (none fetched yet, or not on the list) amounts stay in
	// dinars; only known once the list has loaded.
	const noRate = $derived(rates.loadedOn !== '' && !hasRate(rates.list, chosen));
	let currencyBusy = $state(false);
	let currencyError = $state('');

	async function setCurrency(currency: string, field: 'currency' | 'secondary_currency' = 'currency') {
		if (!profile.data) return;
		currencyBusy = true;
		currencyError = '';
		try {
			const { data } = await put<Profile>('/profile', { display_name: profile.data.display_name, [field]: currency });
			setProfile(data);
		} catch (err) {
			currencyError = message(err);
		} finally {
			currencyBusy = false;
		}
	}
</script>

<section class="card stack" id="izgled" aria-labelledby="izgled-title">
	<div class="spread">
		<h2 id="izgled-title">Izgled</h2>
		<span class="small muted" role="status">{status}</span>
	</div>
	<p class="small muted device-note">Podešavanja važe samo za ovaj uređaj.</p>

	<div class="group">
		<h3 id="font-label">Veličina slova</h3>
		<div class="slider box">
			<span class="aa min" aria-hidden="true">Aa</span>
			<div class="track" style:--steps={FONT_SIZES.length - 1}>
				<span class="line" aria-hidden="true"></span>
				{#each FONT_SIZES as f, i (f)}
					<span class="dot" style:--i={i} aria-hidden="true"></span>
				{/each}
				<input
					type="range"
					min={MIN_FONT}
					max={MAX_FONT}
					step="1"
					value={settings.font_size}
					aria-labelledby="font-label"
					aria-valuetext={`${settings.font_size} px`}
					oninput={(e) => update({ font_size: Number((e.currentTarget as HTMLInputElement).value) })}
				/>
			</div>
			<span class="aa max" aria-hidden="true">Aa</span>
		</div>
	</div>

	<div class="group">
		<h3 id="mode-label">Režim boja</h3>
		<div class="modes" role="group" aria-labelledby="mode-label">
			{#each modes as m (m.mode)}
				<button
					type="button"
					class="mode box"
					class:on={settings.color_mode === m.mode}
					aria-pressed={settings.color_mode === m.mode}
					onclick={() => update({ color_mode: m.mode })}
				>
					{#if m.mode === 'dark'}
						<Moon size={20} aria-hidden="true" />
					{:else if m.mode === 'light'}
						<Sun size={20} aria-hidden="true" />
					{:else}
						<Monitor size={20} aria-hidden="true" />
					{/if}
					{m.label}
				</button>
			{/each}
		</div>
	</div>

	<div class="group">
		<h3 id="theme-label">Tema</h3>
		<!-- Each preview carries its own data-theme, so app.css paints it in
		     that theme, in the current mode and with the current accent. -->
		<div class="themes" role="radiogroup" aria-labelledby="theme-label">
			{#each THEMES as t, i (t.name)}
				<button
					type="button"
					role="radio"
					class="theme"
					data-theme={t.name}
					aria-checked={settings.theme === t.name}
					tabindex={settings.theme === t.name ? 0 : -1}
					onclick={() => update({ theme: t.name })}
					onkeydown={(e) => themeKey(e, i)}
				>
					<span class="mini" aria-hidden="true">
						<span class="mini-bar"></span>
						<span class="mini-card">
							<span class="mini-line"></span>
							<span class="mini-line short"></span>
							<span class="mini-amount"></span>
						</span>
					</span>
					<span class="theme-name">{t.label}</span>
				</button>
			{/each}
		</div>
	</div>

	<div class="group">
		<h3 id="accent-label">Boja naglaska</h3>
		<div class="swatches" role="radiogroup" aria-labelledby="accent-label">
			{#each ACCENTS as a, i (a.name)}
				<button
					type="button"
					role="radio"
					class="swatch"
					data-accent={a.name}
					aria-checked={settings.accent === a.name}
					aria-label={a.label}
					title={a.label}
					tabindex={settings.accent === a.name ? 0 : -1}
					style:--swatch={`var(--accent-${a.name})`}
					onclick={() => update({ accent: a.name })}
					onkeydown={(e) => swatchKey(e, i)}
				></button>
			{/each}
		</div>
	</div>

	<!-- Only where the bottom bar is: a phone, or a narrow window. -->
	<div class="group phone-bar">
		<PhoneBarPicker />
	</div>

	<div class="group">
		<h3 id="currency-label">Valuta prikaza</h3>
		<div class="row currency">
			<select
				aria-labelledby="currency-label"
				value={chosen}
				disabled={!profile.data || currencyBusy}
				onchange={(e) => setCurrency((e.currentTarget as HTMLSelectElement).value)}
			>
				{#each DISPLAY_CURRENCIES as c (c)}
					<option value={c}>{c} – {currencyName(c)}</option>
				{/each}
			</select>
			{#if currencyError}<span class="small error">{currencyError}</span>{/if}
		</div>
		<p class="small muted hint">
			Važi za ceo nalog. Iznosi u drugim valutama preračunavaju se po zvaničnom srednjem kursu Narodne banke Srbije.
		</p>
		{#if noRate}
			<p class="small notice">Kurs za {chosen} još nije dostupan; iznosi se prikazuju u dinarima.</p>
		{/if}
	</div>

	<div class="group">
		<h3 id="secondary-label">Druga valuta</h3>
		<div class="row currency">
			<select
				aria-labelledby="secondary-label"
				value={profile.data?.secondary_currency ?? ''}
				disabled={!profile.data || currencyBusy}
				onchange={(e) => setCurrency((e.currentTarget as HTMLSelectElement).value, 'secondary_currency')}
			>
				<option value="">Nijedna</option>
				{#each DISPLAY_CURRENCIES.filter((c) => c !== chosen) as c (c)}
					<option value={c}>{c} – {currencyName(c)}</option>
				{/each}
			</select>
		</div>
		<p class="small muted hint">
			Prekidačem u zaglavlju prebacujete sve iznose u drugu valutu i nazad, npr. da vidite koliko je nešto u evrima.
		</p>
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
		margin-bottom: 10px;
	}

	.device-note {
		margin: 4px 0 0;
	}

	.group + .group {
		margin-top: 22px;
	}

	@media (min-width: 721px) {
		.phone-bar {
			display: none;
		}
	}

	.currency select {
		max-width: 280px;
	}

	.hint {
		margin: 6px 0 0;
	}

	.error {
		color: var(--danger);
	}

	.box {
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--surface);
	}

	/* Font size: 11 dots on a line; the native range input on top. */
	.slider {
		display: flex;
		align-items: center;
		gap: 14px;
		padding: 12px 16px;
	}

	/* The previews show the ends of the scale, whatever is chosen. */
	.aa {
		color: var(--muted);
		line-height: 1;
	}

	.aa.min {
		font-size: 12px;
	}

	.aa.max {
		font-size: 22px;
	}

	.track {
		--thumb: 22px;
		--pad: calc(var(--thumb) / 2);
		position: relative;
		flex: 1;
		height: 28px;
	}

	.line {
		position: absolute;
		left: var(--pad);
		right: var(--pad);
		top: 50%;
		height: 3px;
		margin-top: -1.5px;
		border-radius: 2px;
		background: var(--muted);
		opacity: 0.6;
	}

	.dot {
		position: absolute;
		top: 50%;
		left: calc(var(--pad) + (100% - var(--thumb)) * var(--i) / var(--steps));
		width: 12px;
		height: 12px;
		border-radius: 50%;
		background: var(--muted);
		transform: translate(-50%, -50%);
	}

	input[type='range'] {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		min-height: 0;
		margin: 0;
		padding: 0;
		border: 0;
		box-shadow: none;
		background: transparent;
		appearance: none;
		cursor: pointer;
	}

	input[type='range']::-webkit-slider-runnable-track {
		background: transparent;
	}

	input[type='range']::-moz-range-track {
		background: transparent;
	}

	input[type='range']::-webkit-slider-thumb {
		appearance: none;
		width: var(--thumb);
		height: var(--thumb);
		border: 0;
		border-radius: 50%;
		background: var(--accent);
		box-shadow: 0 0 0 3px var(--surface);
	}

	input[type='range']::-moz-range-thumb {
		width: var(--thumb);
		height: var(--thumb);
		border: 0;
		border-radius: 50%;
		background: var(--accent);
		box-shadow: 0 0 0 3px var(--surface);
	}

	input[type='range']:focus-visible {
		outline: none;
	}

	input[type='range']:focus-visible::-webkit-slider-thumb {
		box-shadow: 0 0 0 3px var(--surface), 0 0 0 5px var(--accent);
	}

	input[type='range']:focus-visible::-moz-range-thumb {
		box-shadow: 0 0 0 3px var(--surface), 0 0 0 5px var(--accent);
	}

	/* Color mode: three equal boxes. */
	.modes {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 12px;
	}

	.mode {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 8px;
		min-height: 56px;
		color: var(--muted);
		font: inherit;
		font-size: 1.05rem;
		cursor: pointer;
		transition: border-color 0.15s, color 0.15s;
	}

	.mode:hover {
		color: var(--text);
	}

	.mode.on {
		color: var(--accent);
		border-color: var(--accent);
	}


	/* A setting with a switch: the text on the left, the switch on the right. */
	/* Theme previews: a tiny page in each theme. */
	.themes {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(104px, 1fr));
		gap: 12px;
	}

	.theme {
		display: grid;
		gap: 8px;
		padding: 8px 8px 10px;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--bg);
		color: var(--text);
		font: inherit;
		font-size: 0.9rem;
		text-align: center;
		cursor: pointer;
		transition: border-color 0.15s;
	}

	.theme:hover {
		border-color: var(--muted);
	}

	.theme[aria-checked='true'] {
		border-color: var(--accent);
		box-shadow: 0 0 0 1px var(--accent);
	}

	.mini {
		display: grid;
		gap: 6px;
		overflow: hidden;
		border-radius: 6px;
		padding-bottom: 6px;
		background: var(--bg);
	}

	/* The header, as app.css --bar-bg draws it, in this theme. */
	.mini-bar {
		height: 12px;
		background: light-dark(var(--accent), color-mix(in srgb, var(--accent) 14%, var(--bg)));
	}

	.mini-card {
		display: grid;
		grid-template-columns: 1fr auto;
		align-items: center;
		gap: 5px 8px;
		margin: 0 6px;
		padding: 7px;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--surface);
	}

	.mini-line {
		grid-column: 1;
		height: 5px;
		border-radius: 3px;
		background: var(--text);
	}

	.mini-line.short {
		width: 60%;
		background: var(--muted);
	}

	.mini-amount {
		grid-column: 2;
		grid-row: 1 / 3;
		width: 18px;
		height: 8px;
		border-radius: 3px;
		background: var(--accent);
	}

	.theme-name {
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.mode:focus-visible,
	.theme:focus-visible,
	.swatch:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}

	/* Accent swatches. */
	.swatches {
		display: grid;
		grid-template-columns: repeat(9, minmax(0, 32px));
		gap: 12px;
		padding: 4px 6px;
	}

	.swatch {
		width: 100%;
		aspect-ratio: 1;
		padding: 0;
		border: 0;
		border-radius: 50%;
		background: var(--swatch);
		cursor: pointer;
		transition: transform 0.1s;
	}

	.swatch:hover {
		transform: scale(1.08);
	}

	.swatch[aria-checked='true'] {
		box-shadow: 0 0 0 3px var(--surface), 0 0 0 5px var(--swatch);
	}

	@media (max-width: 720px) {
		.slider {
			gap: 10px;
			padding: 10px 12px;
		}

		.track {
			--thumb: 20px;
		}

		.dot {
			width: 8px;
			height: 8px;
		}

		.swatches {
			gap: 7px;
			padding: 4px 4px;
		}

		.modes {
			gap: 8px;
		}

		.mode {
			flex-direction: column;
			gap: 4px;
			min-height: 64px;
			font-size: 0.95rem;
		}
	}
</style>
