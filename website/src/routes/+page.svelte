<svelte:head>
	<title>Kalp | Deploy apps by asking your agent</title>
	<meta
		name="description"
		content="Kalp is an open source, self-hosted app platform for developers and small teams. Your agent edits .kalp/kalp.yaml and applies it through kalp mcp; Kalp builds, routes, and reconciles the app from Git."
	/>
</svelte:head>

<main id="top">
	<section class="hero shell">
		<div class="hero-copy">
			<p class="eyebrow">Open source · Self-hosted</p>
			<h1>Deploy apps by asking your agent.</h1>
			<p class="hero-lead">
				Kalp is a self-hosted app platform. Your agent edits <code>.kalp/kalp.yaml</code> and
				applies it through <code>kalp mcp</code>; Kalp builds, routes, and reconciles the app.
			</p>
			<div class="hero-actions">
				<a class="button" href="/getting-started">Get started</a>
				<a class="button button-secondary" href="https://github.com/ude-p/kalp">
					View on GitHub
				</a>
			</div>
		</div>

		<div
			class="hero-visual"
			aria-label="An agent asks Kalp to deploy an application through MCP, and the application is applied and ready"
		>
			<div class="agent-demo">
				<div class="demo-head">
					<span class="prompt-avatar" aria-hidden="true">
						<svg viewBox="0 0 24 24" width="15" height="15">
							<circle cx="12" cy="8" r="3.2" fill="currentColor" />
							<path
								d="M5.5 19c.8-3.3 3.2-5 6.5-5s5.7 1.7 6.5 5"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								stroke-linecap="round"
							/>
						</svg>
					</span>
					<span>Agent via kalp mcp</span>
				</div>
				<p class="demo-request">
					Deploy my API with 2 replicas on <strong>api.example.com</strong>.
				</p>
				<div class="demo-result">
					<span class="check" aria-hidden="true">✓</span>
					<span>Application applied</span>
					<span class="demo-meta">Ready · in sync</span>
				</div>
			</div>
		</div>
	</section>

	<section class="section shell" id="compare">
		<div class="section-header">
			<p class="eyebrow">Why Kalp</p>
			<h2>Why Kalp over Coolify, Dokploy, or Docker Compose?</h2>
			<p class="section-lead">
				All of them can deploy an application you keep in Git. Kalp is built around continuous
				reconciliation, so your repository stays the source of truth and the platform keeps
				working to match it.
			</p>
		</div>

		<div class="table-wrap">
			<table>
				<thead>
					<tr>
						<th>What you need</th>
						<th>Coolify, Dokploy, or Compose</th>
						<th>Kalp</th>
					</tr>
				</thead>
				<tbody>
					<tr>
						<td>Desired state</td>
						<td data-label="Coolify, Dokploy, or Compose">
							Kept in the platform UI, database, or a file on the host, separate from the code.
						</td>
						<td data-label="Kalp">Kept in Git with the code in <code>.kalp/kalp.yaml</code>.</td>
					</tr>
					<tr>
						<td>Updates</td>
						<td data-label="Coolify, Dokploy, or Compose">
							A deploy runs from a webhook, button, or manual command.
						</td>
						<td data-label="Kalp">
							The controller watches the repository artifact and reconciles new revisions.
						</td>
					</tr>
					<tr>
						<td>Drift</td>
						<td data-label="Coolify, Dokploy, or Compose">
							Out-of-band changes remain until the next deploy or manual fix.
						</td>
						<td data-label="Kalp">
							Kalp fingerprints managed resources, reports drift, and reapplies the declared
							state.
						</td>
					</tr>
					<tr>
						<td>Images</td>
						<td data-label="Coolify, Dokploy, or Compose">
							Coolify and Dokploy build images; Compose builds locally only.
						</td>
						<td data-label="Kalp">
							BuildKit and Cloud Native Buildpacks builds are included for
							<code>kalp://build</code>.
						</td>
					</tr>
					<tr>
						<td>Secrets</td>
						<td data-label="Coolify, Dokploy, or Compose">
							Environment values live in the platform UI or env files on the host.
						</td>
						<td data-label="Kalp">
							SOPS groups are committed to Git and decrypted into Kubernetes Secrets.
						</td>
					</tr>
					<tr>
						<td>Runtime</td>
						<td data-label="Coolify, Dokploy, or Compose">Containers on a Docker host.</td>
						<td data-label="Kalp">
							Kubernetes workloads, services, ingress, volumes, and raw manifests when you need
							them.
						</td>
					</tr>
				</tbody>
			</table>
		</div>

		<p class="compare-note">
			Kalp is not a fit for every setup. It needs a Kubernetes cluster and keeps configuration in
			Git. If you want one Compose file on one host and no cluster, Compose is the simpler tool.
			Kalp is for teams that want Git-driven delivery without assembling builds, GitOps, ingress,
			secrets, and drift repair themselves.
		</p>
	</section>

	<section class="section shell" id="audiences">
		<div class="section-header">
			<h2>Built for self-hosted developers and small teams.</h2>
		</div>

		<div class="audience-grid">
			<article class="audience">
				<p class="audience-label">For self-hosted developers</p>
				<h3>Ship from Git, not from a dashboard.</h3>
				<p>
					Keep application config, routes, builds, and secrets in the repository. Commit a
					change and Kalp applies it, without hand-running Compose commands or redeploying
					through a UI.
				</p>
			</article>

			<article class="audience">
				<p class="audience-label">For small teams</p>
				<h3>One place for the app lifecycle.</h3>
				<p>
					Workloads, volumes, config, overrides, secrets, and raw manifests live in
					<code>.kalp/</code>. Kalp handles builds, pruning, and drift repair so you do not
					need a platform team to keep delivery running.
				</p>
			</article>

			<article class="audience">
				<p class="audience-label">Optional agent workflows</p>
				<h3>Agents can help with the config.</h3>
				<p>
					The <code>kalp mcp</code> server lets an agent edit <code>.kalp/kalp.yaml</code> and
					apply the application through the same validation path as the CLI. Secrets stay
					manual.
				</p>
			</article>
		</div>
	</section>

	<section class="section section-tight shell" id="how-it-works">
		<div class="section-header">
			<h2>How it works.</h2>
		</div>
		<div class="how-grid">
			<p class="how-copy">
				Kalp watches your Git repository through Flux and reconciles the application declared
				in <code>.kalp/kalp.yaml</code>. When a workload uses <code>kalp://build</code>, Kalp
				builds the image with BuildKit or Cloud Native Buildpacks. It applies workloads and
				routes with server-side apply, decrypts SOPS secrets into Kubernetes Secrets, prunes
				stale resources, and repairs drift. Raw manifests under
				<code>.kalp/manifests</code> are reconciled by Flux.
			</p>
			<ol class="flow">
				<li><span>01</span>Git repository updated</li>
				<li><span>02</span>Kalp validates config and builds images when needed</li>
				<li><span>03</span>Workloads, routes, config, and secrets applied</li>
				<li><span>04</span>Drift checked and stale resources pruned</li>
			</ol>
		</div>
	</section>

	<section class="section section-tight shell" id="features">
		<div class="section-header">
			<h2>Included today.</h2>
		</div>
		<div class="feature-grid">
			<article class="feature">
				<h3>Git-driven reconciliation</h3>
				<p>
					Point Kalp at a repository and branch. It validates <code>.kalp/kalp.yaml</code>,
					applies changes, prunes stale resources, and repairs drift.
				</p>
			</article>
			<article class="feature">
				<h3>Image builds included</h3>
				<p>
					Apps using <code>kalp://build</code> get image builds with BuildKit or Cloud Native
					Buildpacks, multiple targets, and registry caching.
				</p>
			</article>
			<article class="feature">
				<h3>Encrypted secrets</h3>
				<p>
					SOPS secret groups are committed to Git and decrypted into Kubernetes Secrets during
					reconciliation. Edit them locally with <code>kalp sops edit</code>.
				</p>
			</article>
			<article class="feature">
				<h3>Raw manifests when needed</h3>
				<p>
					Add files under <code>.kalp/manifests</code>. Kalp validates them, and Flux applies,
					prunes, and corrects drift.
				</p>
			</article>
			<article class="feature">
				<h3>Environment overrides</h3>
				<p>
					Keep one base configuration and override workloads, volumes, and config per
					environment with the <code>environment</code> field on the Application.
				</p>
			</article>
			<article class="feature">
				<h3>CLI, API, and MCP</h3>
				<p>
					Edit config with <code>kalp set</code>, apply with <code>kalp apply</code>, read
					logs, and let agents make config changes through <code>kalp mcp</code>. Secrets stay
					manual.
				</p>
			</article>
		</div>
	</section>

	<section class="open-source-band" id="open-source">
		<div class="shell open-source-grid">
			<div>
				<h2>Kalp is Open Source Software.</h2>
				<p class="section-lead">
					Kalp is licensed under the Apache License 2.0. It is a self-hosted application
					platform for developers and small teams, built to run on Kubernetes with Flux
					handling source artifacts and raw manifests.
				</p>
			</div>
			<div class="open-source-copy">
				<p>
					Have an idea for a feature or found something that could work better? Open an issue
					or explore the controller, CLI, and MCP server on GitHub.
				</p>
				<div class="hero-actions">
					<a class="button" href="https://github.com/ude-p/kalp/issues">Open an issue</a>
					<a class="button button-secondary" href="https://github.com/ude-p/kalp">Controller</a>
					<a class="button button-secondary" href="https://github.com/ude-p/kalp-cli">CLI</a>
				</div>
			</div>
		</div>
	</section>
</main>

<style>
	.hero {
		display: grid;
		grid-template-columns: minmax(0, 1.06fr) minmax(0, 0.94fr);
		gap: 64px;
		align-items: center;
		padding-block: 90px 84px;
	}

	.eyebrow,
	.audience-label {
		margin-bottom: 16px;
		color: var(--accent);
		font-family: var(--font-mono);
		font-size: 0.74rem;
		font-weight: 700;
		letter-spacing: 0.12em;
		text-transform: uppercase;
	}

	h1 {
		margin-bottom: 24px;
		max-width: 14ch;
		font-size: clamp(2.75rem, 5.1vw, 4.35rem);
		font-weight: 760;
		line-height: 1.04;
		letter-spacing: -0.055em;
	}

	.hero-lead {
		margin-bottom: 0;
		max-width: 39rem;
		color: var(--muted);
		font-size: 1.1rem;
		line-height: 1.65;
	}

	.hero-actions {
		display: flex;
		flex-wrap: wrap;
		gap: 12px;
		margin-top: 28px;
	}

	.hero-visual {
		display: flex;
		align-items: center;
		justify-content: center;
		padding: 8px 0;
	}

	.agent-demo {
		width: min(100%, 392px);
		padding: 22px 24px;
		border: 1px solid #d5ddd6;
		border-radius: 16px;
		background: #fbfaf6;
		box-shadow: 0 18px 44px rgba(22, 28, 26, 0.07);
	}

	.demo-head {
		display: flex;
		align-items: center;
		gap: 9px;
		margin-bottom: 14px;
		color: var(--muted);
		font-family: var(--font-mono);
		font-size: 0.64rem;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}

	.prompt-avatar {
		display: grid;
		place-items: center;
		flex: 0 0 auto;
		width: 28px;
		height: 28px;
		border-radius: 50%;
		background: #e4ece8;
		color: var(--accent);
	}

	.demo-request {
		margin: 0;
		color: var(--ink);
		font-size: 0.98rem;
		line-height: 1.5;
	}

	.demo-request strong {
		color: var(--accent-strong);
		font-weight: 650;
	}

	.demo-result {
		display: flex;
		align-items: center;
		gap: 9px;
		margin-top: 16px;
		padding-top: 14px;
		border-top: 1px solid var(--line);
		color: #44524c;
		font-size: 0.85rem;
	}

	.check {
		display: grid;
		place-items: center;
		flex: 0 0 auto;
		width: 18px;
		height: 18px;
		border-radius: 50%;
		background: #3f8f75;
		color: #f8faf8;
		font-size: 0.68rem;
		font-weight: 700;
	}

	.demo-meta {
		margin-left: auto;
		color: #7d8983;
		font-family: var(--font-mono);
		font-size: 0.63rem;
	}

	.section {
		padding-block: 72px;
	}

	.section-tight {
		padding-top: 0;
	}

	.section-header {
		max-width: 720px;
		margin-bottom: 34px;
	}

	h2 {
		margin-bottom: 16px;
		max-width: 18ch;
		font-size: clamp(1.8rem, 3.1vw, 2.55rem);
		font-weight: 730;
		line-height: 1.1;
		letter-spacing: -0.04em;
	}

	.section-lead {
		margin-bottom: 0;
		max-width: 43rem;
		color: var(--muted);
		font-size: 1rem;
		line-height: 1.65;
	}

	.table-wrap {
		margin: 0 0 22px;
		overflow-x: auto;
	}

	table {
		width: 100%;
		min-width: 620px;
		border-collapse: collapse;
		text-align: left;
	}

	th {
		padding: 9px 20px 9px 0;
		border-bottom: 1px solid #c8d0c8;
		color: var(--ink);
		font-size: 0.76rem;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
	}

	th:last-child {
		color: var(--accent-strong);
	}

	td {
		padding: 11px 20px 11px 0;
		border-bottom: 1px solid var(--line);
		color: var(--muted);
		font-size: 0.87rem;
		line-height: 1.55;
		vertical-align: top;
	}

	td:first-child {
		color: var(--ink);
		font-weight: 620;
		white-space: nowrap;
	}

	td:last-child {
		color: var(--ink);
	}

	.compare-note {
		margin: 0;
		max-width: 48rem;
		padding-left: 16px;
		border-left: 2px solid #a9c8bc;
		color: var(--muted);
		font-size: 0.87rem;
		line-height: 1.65;
	}

	.audience-grid {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 40px;
	}

	.audience {
		padding-top: 17px;
		border-top: 1px solid var(--line);
	}

	.audience-label {
		margin-bottom: 11px;
	}

	.audience h3,
	.feature h3 {
		margin: 0 0 8px;
		font-size: 1.06rem;
		font-weight: 680;
		letter-spacing: -0.025em;
	}

	.audience p,
	.feature p,
	.how-copy,
	.open-source-copy p {
		margin-bottom: 0;
		color: var(--muted);
		font-size: 0.93rem;
		line-height: 1.65;
	}

	.audience .audience-label {
		margin-bottom: 11px;
		color: var(--accent);
		font-family: var(--font-mono);
		font-size: 0.74rem;
		font-weight: 700;
		letter-spacing: 0.12em;
		text-transform: uppercase;
	}

	.how-grid {
		display: grid;
		grid-template-columns: minmax(0, 1.2fr) minmax(0, 0.8fr);
		gap: 64px;
		align-items: start;
		padding-top: 22px;
		border-top: 1px solid var(--line);
	}

	.how-copy {
		max-width: 44rem;
		font-size: 0.98rem;
	}

	.flow {
		display: grid;
		gap: 0;
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.flow li {
		display: flex;
		align-items: baseline;
		gap: 14px;
		padding: 12px 0;
		border-bottom: 1px solid var(--line);
		color: var(--ink);
		font-size: 0.92rem;
	}

	.flow li:first-child {
		padding-top: 0;
	}

	.flow span {
		color: var(--accent);
		font-family: var(--font-mono);
		font-size: 0.7rem;
		font-weight: 700;
	}

	.feature-grid {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 34px 40px;
	}

	.feature {
		padding-top: 17px;
		border-top: 1px solid var(--line);
	}

	.open-source-band {
		margin-top: 24px;
		padding-block: 72px;
		border-block: 1px solid var(--line);
		background: var(--paper-deep);
	}

	.open-source-grid {
		display: grid;
		grid-template-columns: minmax(0, 0.95fr) minmax(0, 1.05fr);
		gap: 72px;
		align-items: start;
	}

	.open-source-grid h2 {
		max-width: 14ch;
	}

	.open-source-copy p {
		margin-bottom: 0;
		max-width: 40rem;
	}

	section[id] {
		scroll-margin-top: 88px;
	}

	@media (max-width: 960px) {
		.hero {
			grid-template-columns: 1fr;
			gap: 42px;
			padding-block: 60px;
		}

		.how-grid,
		.open-source-grid {
			grid-template-columns: 1fr;
			gap: 32px;
		}

		.audience-grid {
			grid-template-columns: 1fr;
			gap: 30px;
		}

		.feature-grid {
			grid-template-columns: repeat(2, minmax(0, 1fr));
			gap: 30px;
		}

		.section {
			padding-block: 56px;
		}

		.section-tight {
			padding-top: 0;
		}

		.open-source-band {
			padding-block: 56px;
		}
	}

	@media (max-width: 640px) {
		.agent-demo {
			padding: 18px;
		}

		.feature-grid {
			grid-template-columns: 1fr;
			gap: 28px;
		}

		.table-wrap {
			overflow-x: visible;
		}

		table,
		tbody,
		tr,
		td {
			display: block;
			width: 100%;
			min-width: 0;
		}

		thead {
			display: none;
		}

		tr {
			padding: 14px 0;
			border-bottom: 1px solid var(--line);
		}

		td {
			padding: 0;
			border: 0;
		}

		td:first-child {
			margin-bottom: 8px;
			font-size: 0.95rem;
			font-weight: 680;
			white-space: normal;
		}

		td[data-label]::before {
			display: block;
			margin-bottom: 2px;
			color: var(--accent);
			content: attr(data-label);
			font-family: var(--font-mono);
			font-size: 0.64rem;
			font-weight: 700;
			letter-spacing: 0.08em;
			text-transform: uppercase;
		}

		td[data-label] + td[data-label] {
			margin-top: 10px;
		}

		.hero-actions {
			width: 100%;
		}

		.hero-actions .button {
			width: 100%;
		}
	}
</style>
