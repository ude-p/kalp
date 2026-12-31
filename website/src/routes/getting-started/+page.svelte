<script lang="ts">
	let activeTab = $state<'cli' | 'controller'>('cli');

	const cliInstallSnippet = `curl -fsSL https://raw.githubusercontent.com/ude-p/kalp-cli/main/install.sh | sh`;

	const clusterSnippet = `# Create a Kubernetes cluster on a VM
kalp cluster create production --vm ubuntu@203.0.113.10

# Or install Kalp on an existing cluster
kalp cluster install --kubeconfig ~/.kube/config`;

	const controllerInstallSnippet = `helm repo add kalp https://charts.kalp.dev
helm repo update
helm install kalp kalp/kalp \\
  --namespace kalp-system \\
  --create-namespace`;

	const applicationSnippet = `apiVersion: kalp.io/v1alpha1
kind: Application
metadata:
  name: payments
  namespace: payments-production
spec:
  repository:
    url: https://github.com/example/payments.git
    branch: main
  registry: ghcr.io/example
  environment: production`;

	const configSnippet = `workload:
  api:
    image:
      url: kalp://build
    replicas: 2
    ports: [8080]
    routes:
      - host: api.example.com
        port: 8080`;

	const deploySnippet = `kalp set api --image kalp://build --replicas 2 --port 8080 \\
  --route api.example.com:8080

kalp sops edit
kalp apply \\
  --url https://github.com/acme/api.git \\
  --branch main \\
  --registry ghcr.io/acme \\
  --environment production`;

	const cliSnippet = `${deploySnippet}

kalp logs acme-production acme --component build --build latest
kalp pause
kalp resume
kalp delete workload api`;
</script>

<svelte:head>
	<title>Getting started | Kalp</title>
	<meta
		name="description"
		content="Get started with Kalp using the controller or the Kalp CLI. Set up applications, MCP agent workflows, configuration files, and cluster operations."
	/>
</svelte:head>

<main class="getting-started shell" id="top">
	<div class="docs-layout">
		<aside class="docs-sidebar" aria-label="Getting started navigation">
			<p class="sidebar-label">Getting started</p>
			<nav class="sidebar-nav">
				<a href="#paths">Choose your path</a>
				<a href="#cli">The Kalp CLI</a>
				<a href="#agent-workflows">Agent workflows</a>
				<a href="#commands">Commands and flags</a>
				<a href="#configuration">Configuration files</a>
				<a href="#cluster-workflows">Cluster workflows</a>
			</nav>

			<p class="sidebar-label sidebar-label-second">Documentation</p>
			<nav class="sidebar-nav">
				<a href="/docs#configuration">Configuration</a>
				<a href="/docs#reconciliation">Controller</a>
				<a href="/docs#builds">Builds</a>
				<a href="/docs#secrets">Secrets</a>
			</nav>
		</aside>

		<div class="docs-content">
	<header class="page-head">
		<p class="eyebrow">Getting started</p>
		<h1>Getting started with Kalp.</h1>
		<p class="page-lead">
			Use the Kalp CLI to create or connect to a cluster, deploy and manage applications, and
			serve agent tools. Or install the controller on an existing Kubernetes cluster and keep
			your current workflow.
		</p>
	</header>

	<section class="path-section" id="paths" aria-label="Choose how to use Kalp">
		<div class="tabs" role="tablist" aria-label="Installation paths">
			<button
				class={activeTab === 'cli' ? 'tab active' : 'tab'}
				type="button"
				role="tab"
				id="tab-cli"
				aria-controls="panel-cli"
				aria-selected={activeTab === 'cli'}
				tabindex={activeTab === 'cli' ? 0 : -1}
				onclick={() => (activeTab = 'cli')}
			>
				Use the Kalp CLI
			</button>
			<button
				class={activeTab === 'controller' ? 'tab active' : 'tab'}
				type="button"
				role="tab"
				id="tab-controller"
				aria-controls="panel-controller"
				aria-selected={activeTab === 'controller'}
				tabindex={activeTab === 'controller' ? 0 : -1}
				onclick={() => (activeTab = 'controller')}
			>
				Use the controller
			</button>
		</div>

		<div
			class="tab-panel"
			id="panel-controller"
			role="tabpanel"
			aria-labelledby="tab-controller"
			hidden={activeTab !== 'controller'}
		>
			<p class="panel-lead">
				Keep your GitOps and Kubernetes workflow. Install Kalp as a controller, declare an
				<code>Application</code> resource, and let it reconcile configuration, builds, secrets,
				workloads, and raw manifests.
			</p>

			<ol class="workflow">
				<li>
					<span class="step-number">01</span>
					<div>
						<h3>Install with Helm</h3>
						<p>
							Install Kalp into your cluster with the Helm chart. The chart installs the
							controller, API server, CRDs, and RBAC. Flux source-controller and
							kustomize-controller handle Git artifacts and raw manifests.
						</p>
						<pre class="snippet"><code>{controllerInstallSnippet}</code></pre>
						<p class="snippet-note">
							Prefer plain manifests? Apply the released install manifest with
							<code>kubectl apply -f</code>.
						</p>
					</div>
				</li>
				<li>
					<span class="step-number">02</span>
					<div>
						<h3>Add your application configuration</h3>
						<p>
							Add <code>.kalp/kalp.yaml</code> to your repository. Optionally add encrypted
							secrets in <code>.kalp/secrets.enc.yaml</code> and raw Kubernetes manifests in
							<code>.kalp/manifests</code>.
						</p>
					</div>
				</li>
				<li>
					<span class="step-number">03</span>
					<div>
						<h3>Create an Application</h3>
						<p>
							Point the resource at your repository, branch, registry, and environment. The
							controller derives the application name and reconciles changes from Git.
						</p>
						<pre class="snippet"><code>{applicationSnippet}</code></pre>
					</div>
				</li>
				<li>
					<span class="step-number">04</span>
					<div>
						<h3>Apply it and follow status</h3>
						<p>
							Apply the resource with <code>kubectl</code>. Kalp builds images when needed,
							applies workloads and routes, prunes stale resources, and reports readiness and
							drift in Application status.
						</p>
						<pre class="snippet"><code>kubectl apply -f application.yaml
kubectl get applications -n payments-production</code></pre>
					</div>
				</li>
			</ol>
		</div>

		<div
			class="tab-panel"
			id="panel-cli"
			role="tabpanel"
			aria-labelledby="tab-cli"
			hidden={activeTab !== 'cli'}
		>
			<p class="panel-lead">
				Use the Kalp CLI to install Kalp, create or connect to a cluster, configure applications,
				manage secrets, and serve MCP tools for agents.
			</p>

			<ol class="workflow">
				<li>
					<span class="step-number">01</span>
					<div>
						<h3>Install the CLI</h3>
						<p>
							Install the binary with the install script. Set <code>KALP_URL</code> or pass
							<code>--server</code> when using a remote Kalp API.
						</p>
						<pre class="snippet"><code>{cliInstallSnippet}</code></pre>
					</div>
				</li>
				<li>
					<span class="step-number">02</span>
					<div>
						<h3>Provision or connect to a cluster</h3>
						<p>
							Create a Kubernetes cluster on a VM, or install Kalp on an existing cluster. Both
							paths install Kalp, the Flux controllers, Longhorn, and the controllers and
							tooling the platform needs.
						</p>
						<pre class="snippet"><code>{clusterSnippet}</code></pre>
					</div>
				</li>
				<li>
					<span class="step-number">03</span>
					<div>
						<h3>Configure, secure, and deploy</h3>
						<p>
							Use <code>kalp set</code> and <code>kalp apply</code> from your repository, or
							use MCP tools through your agent to make the same changes. Edit encrypted
							secrets with <code>kalp sops edit</code>. Kalp derives the application name and
							namespace, initializes the environment, and applies the resource with
							server-side apply.
						</p>
						<pre class="snippet"><code>{deploySnippet}</code></pre>
					</div>
				</li>
				<li>
					<span class="step-number">04</span>
					<div>
						<h3>Manage the lifecycle</h3>
						<p>
							Pause or resume Git reconciliation, delete a workload, fetch logs, or run
							<code>kalp mcp</code> for agent workflows.
						</p>
						<pre class="snippet"><code>kalp pause
kalp resume
kalp delete workload api
kalp logs acme-production acme --component build --build latest
kalp mcp</code></pre>
					</div>
				</li>
			</ol>
		</div>
	</section>

	<section class="section" id="cli">
		<div class="section-header">
			<p class="eyebrow">The Kalp CLI</p>
			<h2>Agent tools, commands, and config files.</h2>
			<p class="section-lead">
				The CLI is more than a deployment shortcut. It offers three ways to work with an
				application, backed by the same validation and save path.
			</p>
		</div>

		<div class="capability" id="agent-workflows">
			<div class="capability-head">
				<h3>MCP server for AI agents</h3>
			</div>
			<div class="capability-body">
				<p>
					Run <code>kalp mcp</code> from the repository directory. The server speaks MCP over
					stdio and exposes tools to inspect and change application configuration and apply the
					resulting Application to Kubernetes.
				</p>
				<ul class="feature-list">
					<li><code>apply_application</code> applies the Application to Kubernetes.</li>
					<li>
						<code>set_workload</code>, <code>set_volume</code>, and <code>set_config</code> edit
						<code>.kalp/kalp.yaml</code>, with optional environment overrides.
					</li>
					<li>
						Secrets stay out of MCP. A human edits them with <code>kalp sops edit</code>.
					</li>
				</ul>
				<p class="workflow-label">Typical agent workflow</p>
				<ol class="mini-flow">
					<li>Configure your agent with <code>kalp mcp</code> as its MCP server.</li>
					<li>Ask: “Deploy my API with 2 replicas and expose it on api.example.com.”</li>
					<li>The agent calls <code>set_workload</code> and <code>apply_application</code>.</li>
					<li>Kalp reconciles the change, builds an image if needed, and updates status.</li>
				</ol>
			</div>
		</div>

		<div class="capability" id="commands">
			<div class="capability-head">
				<h3>Direct CLI commands and flags</h3>
			</div>
			<div class="capability-body">
				<p>
					Use commands directly when you want explicit control. Global flags select the cluster
					and API: <code>--server</code> or <code>KALP_URL</code>, <code>--token</code> or
					<code>KALP_TOKEN</code>, <code>--kubeconfig</code>, and <code>--context</code>.
				</p>
				<ul class="feature-list">
					<li><code>kalp apply</code> applies an Application resource.</li>
					<li><code>kalp set</code> edits workloads, volumes, config, and overrides.</li>
					<li><code>kalp sops key</code> and <code>kalp sops edit</code> manage encrypted secrets.</li>
					<li><code>kalp logs</code> fetches application and build logs.</li>
					<li>
						<code>kalp pause</code>, <code>kalp resume</code>, and
						<code>kalp delete workload</code> manage lifecycle state.
					</li>
				</ul>
				<p class="workflow-label">Typical CLI workflow</p>
				<pre class="snippet"><code>{cliSnippet}</code></pre>
			</div>
		</div>

		<div class="capability" id="configuration">
			<div class="capability-head">
				<h3>Configuration files</h3>
			</div>
			<div class="capability-body">
				<p>
					Define the desired application in files and commit them with your code. Kalp watches
					the repository revision, validates the configuration, and reconciles changes.
				</p>
				<pre class="snippet"><code>{configSnippet}</code></pre>
				<ul class="feature-list">
					<li><code>.kalp/kalp.yaml</code> defines workloads, routes, volumes, config, and overrides.</li>
					<li>
						<code>.kalp/secrets.enc.yaml</code> holds SOPS-encrypted secret groups. Edit it
						with <code>kalp sops edit</code>.
					</li>
					<li><code>.kalp/manifests/</code> holds raw manifests applied by Flux.</li>
				</ul>
				<p class="workflow-label">Typical config workflow</p>
				<ol class="mini-flow">
					<li>Commit changes to <code>.kalp/</code> in your repository.</li>
					<li>Kalp fetches the new artifact and calculates the configuration and build hashes.</li>
					<li>The controller builds images when needed and applies the updated workloads.</li>
					<li>Use <code>kalp logs</code> or Application status to verify the result.</li>
				</ol>
			</div>
		</div>
	</section>

	<section class="section cluster-section" id="cluster-workflows">
		<div class="section-header">
			<p class="eyebrow">Cluster workflows</p>
			<h2>Provisioning and cluster setup with the CLI.</h2>
			<p class="section-lead">
				The CLI handles the cluster side too. Create a Kubernetes cluster on a VM, or install
				Kalp, Flux, Longhorn, and the supporting platform tooling on an existing cluster.
			</p>
		</div>

		<div class="cluster-grid">
			<article class="cluster-item">
				<div class="capability-head">
					<h3>Provision a Kubernetes cluster on a VM</h3>
				</div>
				<p>
					Provide a VM over SSH and let the CLI prepare the host, install Kubernetes, and install
					Kalp, the Flux controllers, Longhorn, and the supporting platform tooling.
				</p>
				<p class="workflow-label">Typical workflow</p>
				<ol class="mini-flow">
					<li>Provide the target VM and SSH access.</li>
					<li>The CLI prepares the VM and installs Kubernetes.</li>
					<li>Kalp, Flux, Longhorn, and supporting controllers are installed.</li>
					<li>Applications can be configured and deployed from the CLI or MCP tools.</li>
				</ol>
			</article>

			<article class="cluster-item">
				<div class="capability-head">
					<h3>Install on an existing cluster</h3>
				</div>
				<p>
					Point the CLI at an existing cluster. It installs the Kalp controller, Flux
					controllers, Longhorn, and the other tooling the platform needs, so the cluster is
					ready for applications.
				</p>
				<p class="workflow-label">Typical workflow</p>
				<ol class="mini-flow">
					<li>Point the CLI at an existing cluster with kubeconfig access.</li>
					<li>Install the Kalp CRDs, RBAC, controller, Flux, and Longhorn.</li>
					<li>Initialize an environment namespace and application key.</li>
					<li>Apply and manage applications through the CLI or MCP tools.</li>
				</ol>
			</article>
		</div>
	</section>

	<section class="next-steps">
		<h2>Next steps</h2>
		<div class="next-grid">
			<a href="/docs#configuration">
				<strong>Configuration reference</strong>
				<span>Workloads, routes, volumes, overrides, and secret files.</span>
			</a>
			<a href="/docs#reconciliation">
				<strong>Controller guide</strong>
				<span>Reconciliation flow, status, conditions, and drift repair.</span>
			</a>
			<a href="/docs#builds">
				<strong>Builds</strong>
				<span>BuildKit, Buildpacks, build hashes, and workload image updates.</span>
			</a>
			<a href="/docs#secrets">
				<strong>Secrets</strong>
				<span>SOPS encryption, age keys, and secret editing.</span>
			</a>
		</div>
	</section>
		</div>
	</div>
</main>

<style>
	.getting-started {
		padding-block: 56px 0;
	}

	.page-head {
		max-width: 760px;
		margin-bottom: 40px;
	}

	.capability[id],
	.path-section[id] {
		scroll-margin-top: 88px;
	}

	.eyebrow {
		margin-bottom: 15px;
		color: var(--accent);
		font-family: var(--font-mono);
		font-size: 0.74rem;
		font-weight: 700;
		letter-spacing: 0.12em;
		text-transform: uppercase;
	}

	h1 {
		margin-bottom: 20px;
		max-width: 14ch;
		font-size: clamp(2.5rem, 4.6vw, 4rem);
		font-weight: 760;
		line-height: 1.04;
		letter-spacing: -0.055em;
	}

	.page-lead,
	.panel-lead,
	.section-lead {
		margin-bottom: 0;
		max-width: 44rem;
		color: var(--muted);
		font-size: 1.02rem;
		line-height: 1.65;
	}

	.path-section {
		padding-bottom: 20px;
		border-bottom: 1px solid var(--line);
	}

	.tabs {
		display: flex;
		gap: 30px;
		border-bottom: 1px solid var(--line);
	}

	.tab {
		position: relative;
		padding: 13px 2px;
		border: 0;
		background: transparent;
		color: var(--muted);
		cursor: pointer;
		font-size: 0.94rem;
		font-weight: 650;
		transition: color 140ms ease;
	}

	.tab:hover {
		color: var(--ink);
	}

	.tab:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 3px;
	}

	.tab.active {
		color: var(--ink);
	}

	.tab.active::after {
		position: absolute;
		right: 0;
		bottom: -1px;
		left: 0;
		height: 2px;
		background: var(--accent);
		content: '';
	}

	.tab-panel {
		padding-top: 30px;
	}

	.tab-panel[hidden] {
		display: none;
	}

	.workflow {
		display: grid;
		margin: 30px 0 0;
		padding: 0;
		list-style: none;
	}

	.workflow > li {
		display: grid;
		grid-template-columns: 38px minmax(0, 1fr);
		gap: 14px;
		padding: 22px 0;
		border-top: 1px solid var(--line);
	}

	.step-number {
		color: var(--accent);
		font-family: var(--font-mono);
		font-size: 0.72rem;
		font-weight: 700;
		letter-spacing: 0.06em;
	}

	.workflow h3,
	.capability h3,
	.cluster-item h3 {
		margin: 0 0 7px;
		font-size: 1.04rem;
		font-weight: 680;
		letter-spacing: -0.025em;
	}

	.workflow p,
	.capability p,
	.cluster-item p {
		margin-bottom: 0;
		max-width: 48rem;
		color: var(--muted);
		font-size: 0.93rem;
		line-height: 1.65;
	}

	.section {
		padding-block: 72px;
	}

	.section-header {
		max-width: 760px;
		margin-bottom: 38px;
	}

	h2 {
		margin-bottom: 16px;
		max-width: 18ch;
		font-size: clamp(1.9rem, 3.2vw, 2.65rem);
		font-weight: 730;
		line-height: 1.1;
		letter-spacing: -0.04em;
	}

	.capability {
		display: grid;
		grid-template-columns: minmax(0, 0.72fr) minmax(0, 1.28fr);
		gap: 56px;
		padding: 26px 0 34px;
		border-top: 1px solid var(--line);
	}

	.capability-head {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 16px;
		margin-bottom: 12px;
	}

	.capability > .capability-head {
		display: block;
		margin-bottom: 0;
	}

	.capability-body {
		display: grid;
		gap: 18px;
	}

	.capability-body > p {
		max-width: 52rem;
	}

	.feature-list,
	.mini-flow {
		display: grid;
		gap: 9px;
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.feature-list li {
		position: relative;
		padding-left: 16px;
		color: var(--muted);
		font-size: 0.9rem;
		line-height: 1.55;
	}

	.feature-list li::before {
		position: absolute;
		top: 0.68em;
		left: 0;
		width: 5px;
		height: 5px;
		border-radius: 50%;
		background: var(--accent);
		content: '';
	}

	.workflow-label {
		margin: 4px 0 0;
		color: var(--ink) !important;
		font-size: 0.78rem !important;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}

	.mini-flow {
		margin: 0;
		padding-left: 20px;
		list-style: decimal;
		color: var(--muted);
		font-size: 0.9rem;
		line-height: 1.55;
	}

	.mini-flow li {
		padding-left: 4px;
	}

	.cluster-section {
		padding-top: 0;
	}

	.cluster-grid {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 48px;
	}

	.cluster-item {
		padding-top: 22px;
		border-top: 1px solid var(--line);
	}

	.cluster-item .capability-head {
		margin-bottom: 10px;
	}

	.next-steps {
		margin-top: 12px;
		padding-block: 34px 64px;
		border-top: 1px solid var(--line);
	}

	.next-steps h2 {
		margin-bottom: 20px;
		font-size: 1.35rem;
	}

	.next-grid {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 18px 34px;
	}

	.next-grid a {
		display: flex;
		flex-direction: column;
		gap: 4px;
		padding-top: 12px;
		border-top: 1px solid var(--line);
	}

	.next-grid strong {
		font-size: 0.93rem;
		font-weight: 660;
		transition: color 140ms ease;
	}

	.next-grid a:hover strong {
		color: var(--accent);
	}

	.next-grid span {
		color: var(--muted);
		font-size: 0.84rem;
		line-height: 1.45;
	}

	@media (max-width: 900px) {
		.capability {
			grid-template-columns: 1fr;
			gap: 16px;
		}

		.capability > .capability-head {
			display: flex;
		}
	}

	@media (max-width: 720px) {
		.getting-started {
			padding-block: 48px 20px;
		}

		.tabs {
			gap: 20px;
		}

		.tab {
			font-size: 0.88rem;
		}

		.cluster-grid,
		.next-grid {
			grid-template-columns: 1fr;
			gap: 30px;
		}

		.section {
			padding-block: 52px;
		}

		.cluster-section {
			padding-top: 0;
		}

		.next-steps {
			padding-bottom: 44px;
		}

		.capability-body > .snippet {
			margin-inline: 0;
		}
	}
</style>
