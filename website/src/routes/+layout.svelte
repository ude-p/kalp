<script lang="ts">
	import '../app.css';
	import favicon from '#lib/assets/favicon.svg';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

<header class="site-header">
	<div class="header-inner">
		<a class="brand" href="/" aria-label="Kalp home">
			<span class="brand-mark" aria-hidden="true">
				<svg viewBox="0 0 32 32" width="26" height="26">
					<path d="M8 5v22" stroke="#161c1a" stroke-width="3.4" stroke-linecap="round" />
					<path d="M11 16l13-11" stroke="#1e5c50" stroke-width="3.4" stroke-linecap="round" />
					<path d="M11 16l13 11" stroke="#1e5c50" stroke-width="3.4" stroke-linecap="round" />
				</svg>
			</span>
			<span class="brand-name">kalp</span>
		</a>

		<nav class="nav-links" aria-label="Primary navigation">
			<a href="/getting-started">Getting started</a>
			<a href="/docs">Docs</a>
			<a href="https://github.com/ude-p/kalp-cli">CLI</a>
			<a href="https://github.com/ude-p/kalp">GitHub</a>
		</nav>
	</div>
</header>

{@render children()}

<footer class="site-footer">
	<div class="shell footer-inner">
		<div class="footer-brand">
			<span class="brand-mark small" aria-hidden="true">
				<svg viewBox="0 0 32 32" width="22" height="22">
					<path d="M8 5v22" stroke="#161c1a" stroke-width="3.4" stroke-linecap="round" />
					<path d="M11 16l13-11" stroke="#1e5c50" stroke-width="3.4" stroke-linecap="round" />
					<path d="M11 16l13 11" stroke="#1e5c50" stroke-width="3.4" stroke-linecap="round" />
				</svg>
			</span>
			<p class="footer-name">kalp</p>
		</div>
		<nav class="footer-links" aria-label="Footer navigation">
			<a href="/getting-started">Getting started</a>
			<a href="/docs">Docs</a>
			<a href="https://github.com/ude-p/kalp">GitHub</a>
			<a href="https://github.com/ude-p/kalp-cli">CLI</a>
			<a href="https://github.com/ude-p/kalp/blob/main/LICENSE">License</a>
		</nav>
		<p class="footer-license">
			Apache-2.0 · A self-hosted app platform for developers and small teams.
		</p>
	</div>
</footer>
