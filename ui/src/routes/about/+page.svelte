<script lang="ts">
	// About Sitniš: what it is, who made it, its license, and the code and
	// data it builds on. Open to everyone, signed in or not.
	import { appVersion } from '#lib/update.svelte.ts';

	const components: { name: string; url: string; license: string; what: string }[] = [
		{ name: 'sienna', url: 'https://github.com/dusnm/sienna', license: 'LGPL-3.0', what: 'veb okvir servera' },
		{ name: 'pgx', url: 'https://github.com/jackc/pgx', license: 'MIT', what: 'PostgreSQL drajver' },
		{ name: 'golang-jwt', url: 'https://github.com/golang-jwt/jwt', license: 'MIT', what: 'tokeni za prijavu' },
		{ name: 'gen2brain/h265', url: 'https://github.com/gen2brain/h265', license: 'MIT', what: 'čitanje HEIC fotografija' },
		{ name: 'oksvg i rasterx', url: 'https://github.com/srwiley/oksvg', license: 'BSD-3-Clause', what: 'ikonice pretplata iz SVG-a' },
		{ name: 'excelize', url: 'https://github.com/xuri/excelize', license: 'BSD-3-Clause', what: 'čitanje cenovnika u Excel formatu' },
		{ name: 'Go x/ paketi', url: 'https://pkg.go.dev/golang.org/x', license: 'BSD-3-Clause', what: 'kriptografija, slike, tekst' },
		{ name: 'gopdf', url: 'https://github.com/signintech/gopdf', license: 'MIT', what: 'mesečni izveštaji u PDF-u' },
		{ name: 'webpush-go', url: 'https://github.com/SherClockHolmes/webpush-go', license: 'MIT', what: 'obaveštenja na uređaju' },
		{ name: 'Noto Sans', url: 'https://notofonts.github.io', license: 'OFL-1.1', what: 'font mesečnih izveštaja' },
		{ name: 'uasurfer', url: 'https://github.com/LumenResearch/uasurfer', license: 'Apache-2.0', what: 'prepoznavanje uređaja u sesijama' },
		{ name: 'http-swagger', url: 'https://github.com/swaggo/http-swagger', license: 'MIT', what: 'dokumentacija API-ja' },
		{ name: 'Svelte i SvelteKit', url: 'https://svelte.dev', license: 'MIT', what: 'korisnički interfejs' },
		{ name: 'Lucide', url: 'https://lucide.dev', license: 'ISC', what: 'ikonice' },
		{ name: 'IBM Plex Sans i Mono', url: 'https://github.com/IBM/plex', license: 'OFL-1.1', what: 'fontovi aplikacije (preko Fontsource)' },
		{ name: 'zxing-wasm', url: 'https://github.com/Sec-ant/zxing-wasm', license: 'MIT', what: 'čitanje QR kodova sa računa' },
		{ name: 'ZXing-C++', url: 'https://github.com/zxing-cpp/zxing-cpp', license: 'Apache-2.0', what: 'prepoznavanje QR kodova (u okviru zxing-wasm)' },
		{ name: 'node-qrcode', url: 'https://github.com/soldair/node-qrcode', license: 'MIT', what: 'QR kod za dvostepenu prijavu' },
		{ name: 'tldts', url: 'https://github.com/remusao/tldts', license: 'MIT', what: 'grupisanje pretplata po sajtu' },
		{ name: 'Public Suffix List', url: 'https://publicsuffix.org', license: 'MPL-2.0', what: 'javni sufiksi domena (u okviru tldts)' },
		{ name: 'vokativ-js', url: 'https://github.com/vuk/vokativ-js', license: 'MIT', what: 'vokativ imena u pozdravu (prilagođen kod i rečnik)' },
		{ name: 'Tauri (sa tao i wry)', url: 'https://tauri.app', license: 'Apache-2.0 / MIT', what: 'aplikacija za računar' },
		{
			name: 'Tauri dodaci',
			url: 'https://github.com/tauri-apps/plugins-workspace',
			license: 'Apache-2.0 / MIT',
			what: 'obaveštenja, linkovi sitnis://, dijalozi, ažuriranja i pokretanje pri prijavi (aplikacija za računar)'
		},
		{ name: 'reqwest i rustls', url: 'https://github.com/seanmonstar/reqwest', license: 'Apache-2.0 / MIT', what: 'povezivanje sa serverom (aplikacija za računar)' },
		{ name: 'serde i serde_json', url: 'https://serde.rs', license: 'Apache-2.0 / MIT', what: 'podešavanja i podaci (aplikacija za računar)' },
		{ name: 'url i log', url: 'https://github.com/servo/rust-url', license: 'Apache-2.0 / MIT', what: 'linkovi i dnevnik (aplikacija za računar)' },
		{ name: 'notify-rust', url: 'https://github.com/hoodie/notify-rust', license: 'Apache-2.0 / MIT', what: 'obaveštenja na Linuksu (aplikacija za računar)' },
		{ name: 'webkit2gtk-rs', url: 'https://github.com/tauri-apps/webkit2gtk-rs', license: 'MIT', what: 'prikaz aplikacije na Linuksu (aplikacija za računar)' },
		{ name: 'libloading', url: 'https://github.com/nagisa/rust_libloading', license: 'ISC', what: 'provera biblioteke za ikonicu u traci na Linuksu (aplikacija za računar)' }
	];

	const sources: { name: string; url: string; what: string }[] = [
		{
			name: 'Narodna banka Srbije',
			url: 'https://www.nbs.rs',
			what: 'zvanični srednji kurs dinara, za preračunavanje iznosa u stranim valutama'
		},
		{
			name: 'Portal otvorenih podataka Republike Srbije (data.gov.rs)',
			url: 'https://data.gov.rs',
			what: 'cenovnici trgovinskih lanaca, pod Otvorenom licencom, za automatsko razvrstavanje stavki'
		},
		{
			name: 'Agencija za privredne registre (APR)',
			url: 'https://www.apr.gov.rs',
			what: 'pretežne delatnosti prodavnica, za razvrstavanje stavki'
		},
		{
			name: 'Poreska uprava',
			url: 'https://suf.purs.gov.rs',
			what: 'podaci sa fiskalnih računa, preuzeti sa portala za proveru računa'
		}
	];

	const mit = `MIT License

Copyright (c) 2026 Dušan Mitrović

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.`;
</script>

<svelte:head><title>O aplikaciji · Sitniš</title></svelte:head>

<div class="about stack">
	<header class="hero">
		<img src="/logo.svg" alt="" width="112" height="112" />
		<div>
			<h1>Sitniš</h1>
			<p class="small muted">
				{appVersion ? `Verzija ${appVersion}` : 'Razvojna verzija'} · <a href="/whats-new">Šta je novo</a>
			</p>
			<p class="muted">
				Kućni budžet bez prepisivanja: skenirajte QR kod sa fiskalnog računa, a Sitniš upiše iznos, prodavca i stavke,
				razvrsta ih po kategorijama i pokaže na šta odlazi novac.
			</p>
		</div>
	</header>

	<section class="card stack">
		<h2>Autor</h2>
		<p>
			Sitniš je napravio <strong>Dušan Mitrović</strong>, programer iz Beograda.
		</p>
		<ul class="links">
			<li><a href="https://github.com/dusnm" rel="noopener noreferrer" target="_blank">GitHub: @dusnm</a></li>
			<li><a href="https://dusanmitrovic.rs" rel="noopener noreferrer" target="_blank">dusanmitrovic.rs</a></li>
		</ul>
	</section>

	<section class="card stack">
		<h2>Licenca</h2>
		<p>
			Sitniš je slobodan softver pod <strong>MIT licencom</strong>: smete da ga koristite, menjate i delite, uz zadržavanje
			napomene o autorskim pravima i teksta licence. Softver se daje „takav kakav jeste”, bez ikakve garancije.
		</p>
		<details>
			<summary>Ceo tekst licence</summary>
			<pre>{mit}</pre>
		</details>
	</section>

	<section class="card stack">
		<h2>Privatnost</h2>
		<p>
			Koje podatke ova instanca čuva, zašto, koliko dugo i kome ih šalje, i kako da ih preuzmete ili obrišete:
			<a href="/privacy">Privatnost</a>.
		</p>
	</section>

	<section class="card stack">
		<h2>Otvoreni kod</h2>
		<p class="small muted">Sitniš koristi ove projekte otvorenog koda, svaki pod svojom licencom:</p>
		<ul class="list deps">
			{#each components as c (c.name)}
				<li>
					<span>
						<a href={c.url} rel="noopener noreferrer" target="_blank">{c.name}</a>
						<span class="small muted">— {c.what}</span>
					</span>
					<span class="badge">{c.license}</span>
				</li>
			{/each}
		</ul>
	</section>

	<section class="card stack">
		<h2>Izvori podataka</h2>
		<ul class="sources">
			{#each sources as s (s.name)}
				<li>
					<a href={s.url} rel="noopener noreferrer" target="_blank">{s.name}</a>
					<span class="muted">— {s.what}.</span>
				</li>
			{/each}
		</ul>
	</section>
</div>

<style>
	.about {
		max-width: 720px;
		margin: 0 auto;
	}

	.hero {
		display: flex;
		align-items: center;
		gap: 20px;
	}

	.hero img {
		flex: none;
		border-radius: 24px;
	}

	.hero h1 {
		margin: 0 0 6px;
	}

	.hero p {
		margin: 0;
	}

	/* The description, below the version line. */
	.hero p + p {
		margin-top: 8px;
	}

	h2 {
		margin: 0;
	}

	/* margin-bottom only: the cards' stacks space them from what's above. */
	p {
		margin-bottom: 0;
	}

	.links {
		display: flex;
		flex-wrap: wrap;
		gap: 8px 20px;
		margin-bottom: 0;
		padding: 0;
		list-style: none;
	}

	details summary {
		cursor: pointer;
		color: var(--accent);
		font-weight: 550;
	}

	pre {
		margin: 12px 0 0;
		padding: 12px;
		border-radius: var(--radius-sm);
		background: var(--surface-2);
		font-size: 0.75rem;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}

	.deps {
		margin-bottom: 0;
	}

	.deps li {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: 12px;
		padding: 8px 0;
	}

	.sources {
		margin-bottom: 0;
		padding-left: 1.2em;
	}

	.sources li + li {
		margin-top: 6px;
	}

	@media (max-width: 720px) {
		.hero {
			flex-direction: column;
			text-align: center;
		}
	}
</style>
