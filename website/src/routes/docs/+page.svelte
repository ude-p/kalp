<svelte:head>
	<title>Documentation | Kalp</title>
	<meta
		name="description"
		content="Kalp documentation: architecture, Application resources, configuration, hashes, reconciliation, builds, workloads, secrets, ApplicationKey, logs, CLI, and MCP."
	/>
</svelte:head>

<main class="docs-page shell" id="top">
	<div class="docs-layout">
		<aside class="docs-sidebar" aria-label="Documentation navigation">
			<p class="sidebar-label">Documentation</p>
			<nav class="sidebar-nav">
				<a href="#overview">Overview</a>
				<a href="#architecture">Architecture</a>
				<a href="#application">Application resource</a>
				<a href="#configuration">Configuration</a>
				<a href="#hashes">Hashes</a>
				<a href="#reconciliation">Reconciliation</a>
				<a href="#builds">Builds</a>
				<a href="#workloads">Workloads and drift</a>
				<a href="#secrets">Secrets</a>
				<a href="#applicationkey">ApplicationKey</a>
				<a href="#logs">Logs</a>
				<a href="#cli">CLI and MCP</a>
				<a href="#cluster">Cluster operations</a>
			</nav>

			<p class="sidebar-label sidebar-label-second">More</p>
			<nav class="sidebar-nav">
				<a href="/getting-started">Getting started</a>
				<a href="https://github.com/ude-p/kalp">Controller repository</a>
				<a href="https://github.com/ude-p/kalp-cli">CLI repository</a>
			</nav>
		</aside>

		<div class="docs-content">
			<header class="page-head">
				<p class="eyebrow">Documentation</p>
				<h1>Kalp documentation.</h1>
				<p class="page-lead">
					How Kalp works, how an application is described, and how the controller, CLI, and
					MCP tools fit together.
				</p>
			</header>

			<section class="doc-section" id="overview">
				<h2>Overview</h2>
				<p>
					Kalp is an open source, self-hosted platform for deploying and managing applications
					from Git repositories. A Kalp application is described by an <code>Application</code>
					resource and a small <code>.kalp</code> configuration directory.
				</p>
				<p>
					The controller reads the repository, validates configuration, builds container images
					when needed, applies generated workloads, decrypts SOPS secrets, and continuously
					reconciles the desired state. Flux provides source artifacts and reconciles raw
					manifests. Kubernetes runs the platform underneath.
				</p>
				<p>
					Users can work through the Kalp CLI, directly with Kubernetes resources, or through an
					AI agent using the <code>kalp mcp</code> server.
				</p>
			</section>

			<section class="doc-section" id="architecture">
				<h2>Architecture</h2>
				<p>
					The Kalp manager process runs three controllers in the same binary: the Application
					controller, the Build controller, and the ApplicationKey controller. All client
					operations use the Kubernetes API with kubeconfig.
				</p>
				<div class="arch-diagram-wrap">
					<svg
						class="arch-svg"
						viewBox="0 0 960 560"
						role="img"
						aria-labelledby="arch-title arch-desc"
					>
						<title id="arch-title">Kalp architecture flow</title>
						<desc id="arch-desc">
							Git repository flows through Flux source to the Kalp manager. Application
							controller drives appconfig planning, workload apply, Flux raw manifests, and
							Build controller jobs. The ApplicationKey controller creates namespaces and
							age key Secrets.
						</desc>
						<defs>
							<marker
								id="flow-arrow"
								viewBox="0 0 10 10"
								refX="8"
								refY="5"
								markerWidth="6"
								markerHeight="6"
								orient="auto-start-reverse"
							>
								<path d="M0 0L10 5L0 10z" fill="#8ca79b" />
							</marker>
							<marker
								id="flow-arrow-dashed"
								viewBox="0 0 10 10"
								refX="8"
								refY="5"
								markerWidth="6"
								markerHeight="6"
								orient="auto-start-reverse"
							>
								<path d="M0 0L10 5L0 10z" fill="#a6b7af" />
							</marker>
						</defs>

						<rect class="manager-box" x="420" y="15" width="525" height="150" rx="12" />
						<text class="flow-manager-label" x="440" y="32">Kalp manager</text>

						<g class="flow-node">
							<rect x="20" y="35" width="140" height="60" rx="8" />
							<text class="flow-kicker" x="34" y="52">Source</text>
							<text class="flow-title" x="34" y="69">Git repository</text>
							<text class="flow-sub" x="34" y="83">repo · branch</text>
						</g>

						<g class="flow-node">
							<rect x="205" y="35" width="165" height="60" rx="8" />
							<text class="flow-kicker" x="219" y="52">Flux source</text>
							<text class="flow-title" x="219" y="69">GitRepository artifact</text>
							<text class="flow-sub" x="219" y="83">source tar.gz</text>
						</g>

						<g class="flow-node accent">
							<rect x="440" y="38" width="165" height="78" rx="8" />
							<text class="flow-kicker" x="454" y="56">Controller</text>
							<text class="flow-title" x="454" y="74">Application controller</text>
							<text class="flow-sub" x="454" y="89">reconcile · orchestrate</text>
							<text class="flow-sub" x="454" y="101">status · drift repair</text>
						</g>

						<g class="flow-node">
							<rect x="625" y="38" width="145" height="78" rx="8" />
							<text class="flow-kicker" x="639" y="56">Builds</text>
							<text class="flow-title" x="639" y="74">Build controller</text>
							<text class="flow-sub" x="639" y="89">Jobs · status</text>
							<text class="flow-sub" x="639" y="101">kalp://build</text>
						</g>

						<g class="flow-node">
							<rect x="790" y="38" width="135" height="78" rx="8" />
							<text class="flow-kicker" x="804" y="56">Keys</text>
							<text class="flow-title" x="804" y="74">ApplicationKey</text>
							<text class="flow-sub" x="804" y="89">namespace</text>
							<text class="flow-sub" x="804" y="101">age key Secret</text>
						</g>

						<path class="flow-arrow" d="M160 65 H203" marker-end="url(#flow-arrow)" />
						<path class="flow-arrow" d="M370 65 H438" marker-end="url(#flow-arrow)" />
						<path
							class="flow-arrow"
							d="M605 77 H623"
							marker-end="url(#flow-arrow)"
						/>
						<text class="flow-label" x="575" y="132">writes Build resource</text>

						<g class="flow-node">
							<rect x="20" y="195" width="190" height="70" rx="8" />
							<text class="flow-kicker" x="34" y="213">Configuration</text>
							<text class="flow-title" x="34" y="231">appconfig plan</text>
							<text class="flow-sub" x="34" y="246">ConfigHash · BuildHash</text>
						</g>

						<g class="flow-node">
							<rect x="395" y="195" width="200" height="70" rx="8" />
							<text class="flow-kicker" x="409" y="213">Raw manifests</text>
							<text class="flow-title" x="409" y="231">Flux Kustomization</text>
							<text class="flow-sub" x="409" y="246">.kalp/manifests</text>
						</g>

						<g class="flow-node">
							<rect x="640" y="195" width="180" height="70" rx="8" />
							<text class="flow-kicker" x="654" y="213">Execution</text>
							<text class="flow-title" x="654" y="231">Build Jobs</text>
							<text class="flow-sub" x="654" y="246">BuildKit · Buildpacks</text>
						</g>

						<path
							class="flow-arrow"
							d="M470 116 C470 155, 115 155, 115 193"
							marker-end="url(#flow-arrow)"
						/>
						<path
							class="flow-arrow"
							d="M520 116 V 193"
							marker-end="url(#flow-arrow)"
						/>
						<path
							class="flow-arrow"
							d="M697 116 V 193"
							marker-end="url(#flow-arrow)"
						/>

						<g class="flow-node">
							<rect x="20" y="320" width="190" height="72" rx="8" />
							<text class="flow-kicker" x="34" y="338">Execution</text>
							<text class="flow-title" x="34" y="356">Workload apply</text>
							<text class="flow-sub" x="34" y="371">SSA · fingerprint · prune</text>
						</g>

						<g class="flow-node">
							<rect x="395" y="320" width="200" height="72" rx="8" />
							<text class="flow-kicker" x="409" y="338">Flux</text>
							<text class="flow-title" x="409" y="356">Flux reconciliation</text>
							<text class="flow-sub" x="409" y="371">apply · prune · drift</text>
						</g>

						<g class="flow-node">
							<rect x="640" y="320" width="180" height="72" rx="8" />
							<text class="flow-kicker" x="654" y="338">Output</text>
							<text class="flow-title" x="654" y="356">Registry image</text>
							<text class="flow-sub" x="654" y="371">tagged by BuildHash</text>
						</g>

						<path class="flow-arrow" d="M115 265 V 318" marker-end="url(#flow-arrow)" />
						<path class="flow-arrow" d="M495 265 V 318" marker-end="url(#flow-arrow)" />
						<path class="flow-arrow" d="M730 265 V 318" marker-end="url(#flow-arrow)" />

						<g class="flow-node accent-cluster">
							<rect x="20" y="455" width="800" height="74" rx="10" />
							<text class="flow-kicker" x="36" y="474">Runtime</text>
							<text class="flow-title" x="36" y="493">Kubernetes cluster</text>
							<text class="flow-sub" x="36" y="508"
								>generated workloads · raw manifests · secrets · drift state</text
							>
							<text class="flow-label" x="632" y="477">Kubernetes API</text>
						</g>

						<path class="flow-arrow" d="M115 392 V 453" marker-end="url(#flow-arrow)" />
						<path class="flow-arrow" d="M495 392 V 453" marker-end="url(#flow-arrow)" />
						<path
							class="flow-arrow"
							d="M730 392 C730 425, 760 425, 760 453"
							marker-end="url(#flow-arrow)"
						/>
						<text class="flow-label" x="742" y="426">image pull</text>

						<path
							class="flow-arrow flow-dashed"
							d="M857 116 V 492 H 822"
							marker-end="url(#flow-arrow-dashed)"
						/>
						<text class="flow-label" x="848" y="188" transform="rotate(90 848 188)">
							namespace · key
						</text>

						<path
							class="flow-arrow flow-dashed"
							d="M20 492 H 8 V 8 H 522 V 36"
							marker-end="url(#flow-arrow-dashed)"
						/>
						<text class="flow-label" x="22" y="22">watches · drift</text>
					</svg>
				</div>

				<h3>Ownership</h3>
				<p>
					Kubernetes owner references establish lifecycle ownership. Server-side apply
					establishes field ownership.
				</p>
				<div class="ownership-diagram" role="img" aria-label="Kalp resource ownership tree">
					<div class="owner-root">
						<span class="node-kicker">Owner</span>
						<strong>Application</strong>
					</div>
					<div class="owner-tree">
						<div class="owner-node"><span>GitRepository</span></div>
						<div class="owner-node"><span>Kustomization</span></div>
						<div class="owner-node owner-group">
							<strong>Build</strong>
							<div class="owner-leaf">
								<span>build Jobs</span>
							</div>
						</div>
						<div class="owner-node"><span>key Secret</span></div>
						<div class="owner-node owner-group owner-workloads">
							<strong>Generated workloads</strong>
							<div class="owner-leaf">
								<span>ConfigMap</span>
								<span>Secret</span>
								<span>PersistentVolumeClaim</span>
								<span>Deployment</span>
								<span>StatefulSet</span>
								<span>workload Job</span>
								<span>Service</span>
								<span>Ingress</span>
							</div>
						</div>
					</div>
					<p class="ownership-note">Flux owns raw manifests under <code>.kalp/manifests</code>.</p>
				</div>

				<h3>Components</h3>
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>Component</th>
								<th>Responsibility</th>
							</tr>
						</thead>
						<tbody>
							<tr>
								<td><code>source</code></td>
								<td>Creates and updates the Flux GitRepository and reports artifact readiness.</td>
							</tr>
							<tr>
								<td><code>artifact</code></td>
								<td>Downloads the Flux artifact, verifies its digest, hashes files, and validates raw manifests.</td>
							</tr>
							<tr>
								<td><code>appconfig</code></td>
								<td>Loads and validates <code>.kalp</code> configuration, resolves overrides, and renders workloads.</td>
							</tr>
							<tr>
								<td><code>build</code></td>
								<td>Reconciles Build resources, creates build Jobs, observes results, and reports Build status.</td>
							</tr>
							<tr>
								<td><code>workload</code></td>
								<td>Applies generated resources with server-side apply, prunes stale resources, and manages drift.</td>
							</tr>
							<tr>
								<td><code>manifest</code></td>
								<td>Manages the Flux Kustomization for raw manifests.</td>
							</tr>
							<tr>
								<td><code>controller</code></td>
								<td>Coordinates the Application reconciliation pipeline.</td>
							</tr>
							<tr>
								<td><code>applicationkey</code></td>
								<td>Creates application namespaces and age key Secrets for <code>ApplicationKey</code> resources.</td>
							</tr>
						</tbody>
					</table>
				</div>
			</section>

			<section class="doc-section" id="application">
				<h2>Application resource</h2>
				<p>
					<code>Application</code> is the main Kalp custom resource. It selects the repository,
					registry, and environment, and stores reconciliation status.
				</p>
				<h3>Spec</h3>
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>Field</th>
								<th>Meaning</th>
							</tr>
						</thead>
						<tbody>
							<tr>
								<td><code>repository.url</code></td>
								<td>Git repository URL.</td>
							</tr>
							<tr>
								<td><code>repository.branch</code></td>
								<td>Branch watched by Flux.</td>
							</tr>
							<tr>
								<td><code>repository.secretRef</code></td>
								<td>Optional Secret name copied to the Flux GitRepository.</td>
							</tr>
							<tr>
								<td><code>registry</code></td>
								<td>Container registry for built images.</td>
							</tr>
							<tr>
								<td><code>environment</code></td>
								<td>Selects an environment override from <code>kalp.yaml</code>.</td>
							</tr>
						</tbody>
					</table>
				</div>

				<h3>Status</h3>
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>Field</th>
								<th>Meaning</th>
							</tr>
						</thead>
						<tbody>
							<tr>
								<td><code>processedRevision</code></td>
								<td>Artifact revision that completed validation, build handling, workload apply, and manifest reconciliation.</td>
							</tr>
							<tr>
								<td><code>configHash</code></td>
								<td>Configuration hash of the applied workload plan.</td>
							</tr>
							<tr>
								<td><code>buildHash</code></td>
								<td>Build hash from the latest ready Build applied to workloads.</td>
							</tr>
							<tr>
								<td><code>hasManifests</code></td>
								<td>Whether the current configuration has raw manifests.</td>
							</tr>
							<tr>
								<td><code>conditions</code></td>
								<td><code>Ready</code> and <code>DriftDetected</code> conditions.</td>
							</tr>
						</tbody>
					</table>
				</div>
				<p>
					<code>Ready</code> reasons include <code>InvalidRepositoryURL</code>,
					<code>DuplicateRepository</code>, <code>MissingKey</code>, <code>InvalidSecrets</code>,
					<code>InvalidConfiguration</code>, <code>InvalidBuild</code>,
					<code>BuildInProgress</code>, <code>BuildFailed</code>, and <code>Ready</code>.
					<code>DriftDetected</code> uses reason <code>ManagedResourceChanged</code>.
				</p>
			</section>

			<section class="doc-section" id="configuration">
				<h2>Configuration</h2>
				<p>Application configuration lives in the repository's <code>.kalp</code> directory.</p>
				<pre class="snippet"><code>.kalp/
├── kalp.yaml
├── secrets.enc.yaml
└── manifests/</code></pre>
				<p>
					<code>kalp.yaml</code> is required. <code>secrets.enc.yaml</code> and
					<code>manifests/</code> are optional. Unexpected non-manifest files inside
					<code>.kalp/</code> are rejected.
				</p>

				<h3>kalp.yaml</h3>
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>Field</th>
								<th>Meaning</th>
							</tr>
						</thead>
						<tbody>
							<tr>
								<td><code>workload</code></td>
								<td>Named workloads to deploy. At least one is required.</td>
							</tr>
							<tr>
								<td><code>volume</code></td>
								<td>Named volume sizes, using the <code>longhorn</code> storage class.</td>
							</tr>
							<tr>
								<td><code>config</code></td>
								<td>Named key-value groups rendered as ConfigMaps.</td>
							</tr>
							<tr>
								<td><code>overrides</code></td>
								<td>Environment-specific changes to workloads, volumes, and config.</td>
							</tr>
						</tbody>
					</table>
				</div>

				<h3>Workload fields</h3>
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>Field</th>
								<th>Meaning</th>
							</tr>
						</thead>
						<tbody>
							<tr>
								<td><code>type</code></td>
								<td><code>deployment</code>, <code>stateful</code>, or <code>job</code>. Default is <code>deployment</code>.</td>
							</tr>
							<tr>
								<td><code>image</code></td>
								<td>Image object with <code>url</code> and optional <code>dockerfile</code> and <code>target</code>. Use <code>kalp://build</code> for repository builds.</td>
							</tr>
							<tr>
								<td><code>replicas</code></td>
								<td>Replica count. For Jobs this sets parallelism and completions.</td>
							</tr>
							<tr>
								<td><code>cpu</code>, <code>memory</code></td>
								<td>Kubernetes resource requests and limits.</td>
							</tr>
							<tr>
								<td><code>ports</code></td>
								<td>TCP ports. A Service is created when the list is not empty.</td>
							</tr>
							<tr>
								<td><code>env</code></td>
								<td>Literal environment variables.</td>
							</tr>
							<tr>
								<td><code>config</code>, <code>secrets</code></td>
								<td>ConfigMap and Secret group names imported with <code>envFrom</code>.</td>
							</tr>
							<tr>
								<td><code>command</code>, <code>args</code></td>
								<td>Container command and arguments.</td>
							</tr>
							<tr>
								<td><code>mounts</code></td>
								<td>Map from volume name to container mount path.</td>
							</tr>
							<tr>
								<td><code>routes</code></td>
								<td>Ingress routes with <code>host</code>, <code>port</code>, optional <code>paths</code>, and <code>tls</code>.</td>
							</tr>
						</tbody>
					</table>
				</div>
				<p>
					Kalp also injects <code>POD_NAME</code>, <code>POD_NAMESPACE</code>,
					<code>POD_IP</code>, and <code>NODE_NAME</code> from the Kubernetes Downward API.
					An explicit <code>env</code> entry with the same name overrides the built-in value.
				</p>
				<p>
					Routes with the same host merge into one Ingress rule. <code>paths</code> defaults
					to <code>[/]</code>. <code>tls: true</code> makes the controller derive the TLS
					Secret, add the Ingress TLS settings, and configure cert-manager. For advanced
					ingress settings, omit <code>routes</code> and define the Ingress in
					<code>.kalp/manifests/</code>.
				</p>

				<h3>Environment overrides</h3>
				<p>
					<code>overrides</code> maps an environment name to partial <code>workload</code>,
					<code>volume</code>, and <code>config</code> values. Provided workload fields replace
					base fields. <code>env</code> and <code>mounts</code> maps merge with base values,
					<code>volume</code> merges with base values, and <code>config</code> merges by group
					and key.
				</p>
				<pre class="snippet"><code>workload:
  api:
    image:
      url: kalp://build
      dockerfile: Dockerfile
      target: production
    replicas: 2
    ports: [8080]
    config: [app]
    secrets: [database]
    routes:
      - host: api.example.com
        port: 8080
        paths: [/]
        tls: true

overrides:
  staging:
    workload:
      api:
        replicas: 1</code></pre>
			</section>

			<section class="doc-section" id="hashes">
				<h2>Hashes</h2>
				<p>Kalp uses three hashes to decide what to rebuild and re-render.</p>
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>Hash</th>
								<th>Inputs</th>
								<th>Purpose</th>
							</tr>
						</thead>
						<tbody>
							<tr>
								<td><code>ConfigHash</code></td>
								<td>Files under <code>.kalp/</code>, excluding <code>.kalp/manifests/</code>.</td>
								<td>Triggers workload re-rendering when configuration changes.</td>
							</tr>
							<tr>
								<td><code>SourceHash</code></td>
								<td>Regular files outside <code>.kalp/</code>, including paths and content hashes.</td>
								<td>Captures the source context and Dockerfile contents.</td>
							</tr>
							<tr>
								<td><code>BuildHash</code></td>
								<td>
									<code>SourceHash</code>, registry, and each resolved build unit: name,
									Dockerfile path, target, image repository, Dockerfile presence.
								</td>
								<td>Triggers new image builds and identifies image tags.</td>
							</tr>
						</tbody>
					</table>
				</div>
				<p>
					Environment overrides resolve before BuildHash is calculated. Changing
					<code>image.dockerfile</code>, <code>image.target</code>, the registry, or repository
					files changes BuildHash. Changing replicas or ports changes ConfigHash only.
				</p>
			</section>

			<section class="doc-section" id="reconciliation">
				<h2>Reconciliation</h2>
				<p>The Application controller runs one pipeline on each reconcile.</p>
				<ol class="doc-list">
					<li>Load the private key and ensure the owned Flux GitRepository.</li>
					<li>Wait for a ready artifact for the current GitRepository generation.</li>
					<li>
						When the artifact revision is new, or drift repair is needed, download the artifact
						and validate configuration.
					</li>
					<li>
						For a new revision, validate raw manifests, derive build units, calculate BuildHash,
						and create or update the owned <code>&lt;application&gt;-build</code> resource.
					</li>
					<li>Wait for Build status to match the Build generation and hash.</li>
					<li>Plan and apply workloads when configuration, build, or drift requires it.</li>
					<li>Reconcile the Flux Kustomization for <code>.kalp/manifests</code>.</li>
					<li>Set <code>Ready=True</code> and record <code>processedRevision</code>.</li>
				</ol>
				<p>
					Configuration validation errors stop reconciliation with a failure condition. A
					failed Build sets <code>BuildFailed</code> in Application status and blocks workload
					apply.
				</p>
			</section>

			<section class="doc-section" id="builds">
				<h2>Builds</h2>
				<p>
					When workloads use <code>kalp://build</code>, the Application controller creates one
					owned <code>Build</code> resource per Application. The Build spec contains the
					artifact URL and digest, BuildHash, and build units.
				</p>
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>Build mode</th>
								<th>When it is used</th>
							</tr>
						</thead>
						<tbody>
							<tr>
								<td>BuildKit</td>
								<td>The unit Dockerfile exists in the artifact.</td>
							</tr>
							<tr>
								<td>Cloud Native Buildpacks</td>
								<td>The unit uses the default Dockerfile with no target and no Dockerfile file exists.</td>
							</tr>
						</tbody>
					</table>
				</div>
				<p>
					The Build controller creates one Job per unit, cancels unfinished Jobs from older
					build hashes, downloads and verifies the artifact in an init container, builds and
					pushes the image, and records Build status: <code>observedGeneration</code>,
					<code>buildHash</code>, and a <code>Ready</code> condition with reasons
					<code>Building</code>, <code>Ready</code>, or <code>Failed</code>.
				</p>
				<p>
					Images are tagged with the BuildHash. Cache references are stable per image
					repository. A failed Build is terminal for that Build spec, and a new revision starts
					a new attempt.
				</p>
			</section>

			<section class="doc-section" id="workloads">
				<h2>Workloads and drift</h2>
				<p>
					Generated resources are applied with server-side apply using field manager
					<code>kalp</code>. After apply, Kalp reads each live object and stores a fingerprint in
					the <code>kalp.io/applied-hash</code> annotation.
				</p>
				<ul class="doc-bullets">
					<li>Resources with an older <code>kalp.io/config-hash</code> are pruned.</li>
					<li>Built-image workload Jobs with an older <code>kalp.io/build-id</code> are pruned.</li>
					<li>Watch events record managed resource changes for drift checks.</li>
					<li>Drift compares live fingerprints with stored annotations and sets <code>DriftDetected</code>.</li>
					<li>A successful workload apply removes the drift condition.</li>
				</ul>
				<p>
					Raw manifests in <code>.kalp/manifests/</code> are validated by Kalp and reconciled by
					Flux through the owned <code>kalp-&lt;application&gt;</code> Kustomization.
				</p>
			</section>

			<section class="doc-section" id="secrets">
				<h2>Secrets</h2>
				<p>
					Kalp uses one age key pair per Application. The private and public keys live in the
					Secret <code>&lt;application&gt;-sops-key</code> in the Application namespace. The
					Application owns that Secret.
				</p>
				<p>
					<code>.kalp/secrets.enc.yaml</code> is SOPS-encrypted YAML with one key group and an
					age master key matching the Application private key. During reconciliation, Kalp
					decrypts the file, validates the integrity code, and creates one Kubernetes Secret per
					top-level group named <code>&lt;application&gt;-&lt;group&gt;</code>.
				</p>
				<p>
					Use <code>kalp sops key</code> to fetch the public key from the
					<code>ApplicationKey</code> status and <code>kalp sops edit</code> to read the key
					Secret with kubeconfig, decrypt locally, edit, and re-encrypt.
				</p>
			</section>

			<section class="doc-section" id="applicationkey">
				<h2>ApplicationKey</h2>
				<p>
					<code>ApplicationKey</code> is a cluster-scoped resource. It requests the namespace
					<code>&lt;application&gt;-&lt;environment&gt;</code> and the age key pair in the
					Secret <code>&lt;application&gt;-sops-key</code>.
				</p>
				<pre class="snippet"><code>apiVersion: kalp.io/v1alpha1
kind: ApplicationKey
metadata:
  name: payments-production
spec:
  application: payments
  environment: production</code></pre>
				<p>
					The controller creates the namespace with Kalp labels and creates the key Secret when
					it is missing. If the Secret exists with valid key data, the controller returns the
					existing public key. It does not rotate keys automatically.
				</p>
				<p>
					Status contains <code>namespace</code>, <code>secretName</code>,
					<code>publicKey</code>, and a <code>Ready</code> condition. Deleting
					<code>ApplicationKey</code> does not delete the namespace or the Secret. Deleting the
					namespace deletes the Secret, and the Application controller adds its owner reference
					to the Secret when the Application exists.
				</p>
			</section>

			<section class="doc-section" id="logs">
				<h2>Logs</h2>
				<p>
					Fluent Bit collects container logs and sends them to Loki in the
					<code>logging</code> namespace. <code>kalp logs</code> queries Loki through the
					Kubernetes API service proxy using kubeconfig. No Ingress or Kalp API server is
					required.
				</p>
				<pre class="snippet"><code>GET /api/v1/namespaces/logging/services/http:loki:3100/proxy/loki/api/v1/query_range</code></pre>
				<p>
					The CLI resolves <code>Application.status.buildHash</code> when
					<code>--build latest</code> is used, filters logs by component, workload, build,
					time range, and tail limit, and prints newline-delimited JSON.
				</p>
				<p>
					The caller needs <code>services/proxy</code> permission in the
					<code>logging</code> namespace. Loki runs with authentication disabled, so that
					permission allows querying all logs stored in Loki.
				</p>
			</section>

			<section class="doc-section" id="cli">
				<h2>CLI and MCP</h2>
				<p>
					The Kalp CLI applies Applications, edits configuration, manages encrypted secrets,
					reads logs, manages cluster operations, and serves MCP tools for agents.
				</p>
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>Command</th>
								<th>Purpose</th>
							</tr>
						</thead>
						<tbody>
							<tr>
								<td><code>kalp apply</code></td>
								<td>Create or read <code>ApplicationKey</code> and apply an Application resource.</td>
							</tr>
							<tr>
								<td><code>kalp set</code></td>
								<td>Edit workloads, volumes, config, and environment overrides in <code>.kalp/kalp.yaml</code>.</td>
							</tr>
							<tr>
								<td><code>kalp sops key</code>, <code>kalp sops edit</code></td>
								<td>Fetch the SOPS public key or edit encrypted secrets.</td>
							</tr>
							<tr>
								<td><code>kalp logs</code></td>
								<td>Query workload or build logs.</td>
							</tr>
							<tr>
								<td><code>kalp pause</code>, <code>kalp resume</code></td>
								<td>Pause or resume Git reconciliation for an application.</td>
							</tr>
							<tr>
								<td><code>kalp delete workload</code></td>
								<td>Delete a workload from an application.</td>
							</tr>
							<tr>
								<td><code>kalp mcp</code></td>
								<td>Run the MCP server on stdio.</td>
							</tr>
						</tbody>
					</table>
				</div>

				<h3>MCP tools</h3>
				<p>
					<code>kalp mcp</code> exposes <code>apply_application</code>,
					<code>set_workload</code>, <code>set_volume</code>, and <code>set_config</code> over
					stdio. Tool calls share CLI validation and save paths. Secrets stay out of MCP and
					remain a manual <code>kalp sops edit</code> workflow.
				</p>
				<p>
					Global CLI flags are <code>--kubeconfig</code> and <code>--context</code>. The CLI
					uses kubeconfig for all Kubernetes access. There is no Kalp API URL or bearer token.
				</p>
			</section>

			<section class="doc-section" id="cluster">
				<h2>Cluster operations</h2>
				<p>
					The CLI can create a Kubernetes cluster on a VM or install Kalp on an existing
					cluster.
				</p>
				<pre class="snippet"><code># Provision a Kubernetes cluster on a VM
kalp cluster create production --host ubuntu@203.0.113.10

# Install Kalp on an existing cluster
kalp cluster install --kubeconfig ~/.kube/config</code></pre>
				<p>
					Both paths install Kalp, the Flux controllers, Longhorn, and the supporting platform
					tooling. Existing clusters use kubeconfig and Kubernetes RBAC to install CRDs, RBAC,
					controllers, and charts through the Kubernetes API server.
				</p>
			</section>

			<section class="doc-section doc-footer-section">
				<h2>Source and help</h2>
				<p>
					The controller source lives at
					<a href="https://github.com/ude-p/kalp">github.com/ude-p/kalp</a>. The CLI source lives
					at <a href="https://github.com/ude-p/kalp-cli">github.com/ude-p/kalp-cli</a>. Open an
					issue for bugs or feature requests.
				</p>
			</section>
		</div>
	</div>
</main>

<style>
	.docs-page {
		padding-block: 56px 68px;
	}

	.page-head {
		max-width: 760px;
		margin-bottom: 40px;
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

	.page-lead {
		margin-bottom: 0;
		max-width: 44rem;
		color: var(--muted);
		font-size: 1.02rem;
		line-height: 1.65;
	}

	.arch-diagram-wrap {
		margin: 22px 0 30px;
		padding: 18px;
		overflow-x: auto;
		border: 1px solid var(--line);
		border-radius: 12px;
		background: #fbfaf6;
	}

	.arch-svg {
		display: block;
		width: 100%;
		min-width: 780px;
		height: auto;
	}

	.flow-node rect {
		fill: var(--paper);
		stroke: #d4ddd5;
		stroke-width: 1.5;
	}

	.flow-node.accent rect {
		fill: var(--accent-soft);
		stroke: #a9c8bc;
	}

	.flow-node.accent-cluster rect {
		fill: #eff4f0;
		stroke: #b8d0c5;
	}

	.arch-svg text {
		fill: var(--ink);
		font-family: var(--font-sans);
	}

	.arch-svg .flow-kicker {
		fill: var(--accent);
		font-family: var(--font-mono);
		font-size: 8.5px;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}

	.arch-svg .flow-title {
		font-family: var(--font-sans);
		font-size: 12px;
		font-weight: 650;
	}

	.arch-svg .flow-sub,
	.arch-svg .flow-label,
	.arch-svg .flow-manager-label {
		fill: var(--muted);
		font-family: var(--font-mono);
		font-size: 8.5px;
	}

	.arch-svg .flow-label {
		font-size: 8px;
	}

	.arch-svg .flow-manager-label {
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}

	.flow-arrow {
		fill: none;
		stroke: #8ca79b;
		stroke-width: 1.4;
	}

	.flow-dashed {
		stroke: #a6b7af;
		stroke-dasharray: 4 4;
	}

	.manager-box {
		fill: none;
		stroke: #c9d4cc;
		stroke-width: 1.2;
		stroke-dasharray: 5 5;
	}

	.ownership-diagram {
		margin: 20px 0 28px;
		padding: 24px;
		border: 1px solid var(--line);
		border-radius: 12px;
		background: #fbfaf6;
	}

	.owner-root {
		display: inline-flex;
		flex-direction: column;
		gap: 2px;
		padding: 10px 14px;
		border: 1px solid #a9c8bc;
		border-radius: 8px;
		background: var(--accent-soft);
	}

	.owner-root strong {
		font-size: 0.9rem;
		font-weight: 680;
	}

	.owner-tree {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 10px;
		margin: 16px 0 0 22px;
		padding-left: 20px;
		border-left: 1px solid #b8cbc1;
	}

	.owner-node {
		position: relative;
		padding: 10px 12px;
		border: 1px solid #d4ddd5;
		border-radius: 8px;
		background: var(--paper);
		color: var(--ink);
		font-size: 0.84rem;
	}

	.owner-node::before {
		position: absolute;
		top: 50%;
		left: -21px;
		width: 20px;
		border-top: 1px solid #b8cbc1;
		content: '';
	}

	.owner-group {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}

	.owner-group strong {
		font-size: 0.84rem;
		font-weight: 650;
	}

	.owner-workloads {
		grid-column: span 2;
	}

	.owner-leaf {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
		margin-top: 2px;
		padding-top: 8px;
		border-top: 1px solid var(--line);
	}

	.owner-leaf span {
		padding: 3px 7px;
		border: 1px solid #d4ddd5;
		border-radius: 5px;
		background: var(--paper);
		color: var(--muted);
		font-family: var(--font-mono);
		font-size: 0.65rem;
	}

	.ownership-note {
		margin: 16px 0 0 !important;
		color: var(--muted);
		font-size: 0.84rem !important;
	}

	.doc-section {
		padding-top: 30px;
		padding-bottom: 38px;
		border-top: 1px solid var(--line);
		scroll-margin-top: 88px;
	}

	.doc-section h2 {
		margin-bottom: 16px;
		max-width: 20ch;
		font-size: clamp(1.7rem, 2.9vw, 2.35rem);
		font-weight: 730;
		line-height: 1.1;
		letter-spacing: -0.04em;
	}

	.doc-section h3 {
		margin: 28px 0 9px;
		font-size: 1.05rem;
		font-weight: 680;
		letter-spacing: -0.025em;
	}

	.doc-section p {
		margin-bottom: 14px;
		max-width: 50rem;
		color: var(--muted);
		font-size: 0.94rem;
		line-height: 1.68;
	}

	.doc-section p:last-child {
		margin-bottom: 0;
	}

	.doc-list,
	.doc-bullets {
		display: grid;
		gap: 9px;
		margin: 0 0 16px;
		padding-left: 22px;
		color: var(--muted);
		font-size: 0.94rem;
		line-height: 1.6;
	}

	.doc-bullets {
		padding-left: 18px;
	}

	.table-wrap {
		margin: 16px 0 18px;
		overflow-x: auto;
	}

	table {
		width: 100%;
		border-collapse: collapse;
		text-align: left;
	}

	th {
		padding: 8px 16px 8px 0;
		border-bottom: 1px solid #c8d0c8;
		color: var(--ink);
		font-size: 0.77rem;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
	}

	td {
		padding: 10px 16px 10px 0;
		border-bottom: 1px solid var(--line);
		color: var(--muted);
		font-size: 0.88rem;
		line-height: 1.5;
		vertical-align: top;
	}

	td:first-child {
		min-width: 150px;
		color: var(--ink);
	}

	.doc-section a {
		color: var(--accent);
		text-decoration: underline;
		text-underline-offset: 2px;
	}

	.doc-footer-section {
		padding-bottom: 0;
	}

	@media (max-width: 900px) {
		.owner-tree {
			grid-template-columns: 1fr;
		}

		.owner-workloads {
			grid-column: auto;
		}
	}

	@media (max-width: 720px) {
		.arch-diagram-wrap,
		.ownership-diagram {
			padding: 14px;
		}

		.docs-page {
			padding-block: 44px 48px;
		}

		.doc-section {
			padding-top: 24px;
			padding-bottom: 30px;
		}

		.doc-section p,
		.doc-list,
		.doc-bullets {
			font-size: 0.9rem;
		}
	}
</style>
