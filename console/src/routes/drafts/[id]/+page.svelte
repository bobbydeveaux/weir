<script lang="ts">
	import { page } from '$app/state';
	import { api, toApiError } from '#lib/api.ts';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Time from '#lib/components/Time.svelte';
	import Yaml from '#lib/components/Yaml.svelte';
	import { diffLines } from '#lib/diff.ts';
	import { useQuery } from '#lib/query.svelte.ts';

	const id = $derived(page.params.id ?? '');
	const draft = useQuery(() => (id ? api.draft(id) : null));

	// The version it would replace, for the comparison. Nothing to fetch for a
	// workflow that has never been published.
	const live = useQuery(() => {
		const d = draft.data;
		return d && d.live_version ? api.definition(d.namespace, d.name) : null;
	});

	const d = $derived(draft.data);
	const open = $derived(d?.state === 'open');
	// Someone has published the workflow since this draft was saved.
	const stale = $derived(!!d && open && (d.live_version ?? 0) !== (d.based_on_version ?? 0));
	// What the workflow names, as the server read it from the parsed definition.
	const named = $derived(d?.uses ?? null);
	const changes = $derived(d && live.data ? diffLines(live.data.source, d.definition) : null);
	const added = $derived(changes?.filter((l) => l.sign === '+').length ?? 0);
	const removed = $derived(changes?.filter((l) => l.sign === '-').length ?? 0);

	let view = $state<'changes' | 'whole'>('changes');
	let busy = $state('');
	let error = $state('');
	let published = $state<number | null>(null);
	let confirming = $state(false);

	async function publish() {
		busy = 'publish';
		error = '';
		try {
			published = (await api.publishDraft(id)).version;
		} catch (e) {
			error = toApiError(e).message;
		} finally {
			busy = '';
			draft.reload();
		}
	}

	async function discard() {
		busy = 'discard';
		error = '';
		try {
			await api.discardDraft(id);
			confirming = false;
		} catch (e) {
			error = toApiError(e).message;
		} finally {
			busy = '';
			draft.reload();
		}
	}
</script>

<svelte:head><title>{d ? `${d.namespace}/${d.name} draft` : 'Draft'} · Weir console</title></svelte:head>

<div class="page">
	<nav class="crumbs" aria-label="Where you are"><a href="/drafts">Drafts</a><span aria-hidden="true">/</span><span class="mono">{id.slice(0, 8)}</span></nav>

	{#if draft.error && !d}
		<ErrorNote error={draft.error} what="this draft" />
	{:else if !d}
		<div class="panel panel-body"><div class="skeleton" style="height: 240px"></div></div>
	{:else}
		<div class="page-head">
			<div>
				<h1 class="mono"><span class="muted">{d.namespace}/</span>{d.name}</h1>
				<p class="sub">
					{#if d.based_on_version}A change to version {d.based_on_version}.{:else}A new workflow.{/if}
					Saved by <span class="mono">{d.saved_by}</span>, <Time at={d.saved_at} />.
				</p>
			</div>
			<span class="tag state-{d.state}">{d.state === 'superseded' ? 'replaced' : d.state}</span>
		</div>

		<section class="panel">
			<div class="panel-head"><h3>What was asked for</h3></div>
			<div class="panel-body asked">{d.description}</div>
		</section>

		{#if published !== null || d.state === 'published'}
			<div class="note ok" role="status">
				<strong>Published as version {published ?? d.published_version}</strong>
				<span>
					{#if d.closed_by}By <span class="mono">{d.closed_by}</span>. {/if}
					<a class="link" href="/workflows/{d.namespace}/{d.name}">Open the workflow</a>
				</span>
			</div>
		{:else if d.state === 'discarded'}
			<div class="note" role="status"><strong>Discarded</strong><span>By <span class="mono">{d.closed_by}</span>. Nothing was published.</span></div>
		{:else if d.state === 'superseded'}
			<div class="note" role="status"><strong>Replaced by a later draft</strong><span>Nothing was published from this one.</span></div>
		{:else if stale}
			<div class="note warn" role="alert">
				<strong>The live version has moved</strong>
				<span>
					This draft was written against {d.based_on_version ? `version ${d.based_on_version}` : 'a workflow that had not been published'}, and the live version is now
					{d.live_version}. It cannot be published: what you would be comparing it with is no longer live. Ask for it to be saved again.
				</span>
			</div>
		{/if}

		{#if d.warnings.length > 0 || d.not_yet_enforced.length > 0}
			<section class="panel">
				<div class="panel-head"><h3>Before you publish</h3></div>
				<ul class="panel-body points">
					{#each d.warnings as w (w)}<li><span class="tag t-warn">warning</span> {w}</li>{/each}
					{#each d.not_yet_enforced as u (u)}
						<li><span class="tag">not enforced</span> <code class="mono">{u}</code> is accepted, and Weir does not act on it yet.</li>
					{/each}
				</ul>
			</section>
		{/if}

		{#if named}
			<section class="panel">
				<div class="panel-head"><h3>What it uses</h3></div>
				<dl class="kv panel-body">
					<dt>Handlers</dt>
					<dd>{#each named.handlers as h (h)}<code class="mono chip">{h}</code>{:else}<span class="muted">None</span>{/each}</dd>
					<dt>Connections</dt>
					<dd>{#each named.connections as c (c)}<code class="mono chip">{c}</code>{:else}<span class="muted">None: it calls nothing outside Weir</span>{/each}</dd>
					<dt>Agent tools</dt>
					<dd>{#each named.tools as t (t)}<code class="mono chip">{t}</code>{:else}<span class="muted">None</span>{/each}</dd>
					<dt>Shell hosts</dt>
					<dd>{#each named.shell_hosts as h (h)}<code class="mono chip">{h}</code>{:else}<span class="muted">None: no agent's shell reaches the network</span>{/each}</dd>
					<dt>Prompts</dt>
					<dd>
						{#each named.prompts as p (p)}
							<code class="mono chip">{p}</code>{#if d.prompts.some((x) => `${x.key}@${x.version}` === p)}<span class="tag new">new</span>{/if}
						{:else}<span class="muted">None: no step uses a model</span>{/each}
					</dd>
				</dl>
			</section>
		{/if}

		<section class="panel">
			<div class="panel-head">
				<h3>The workflow</h3>
				{#if changes}
					<div class="row">
						<span class="muted counts"><span class="plus">+{added}</span> <span class="minus">−{removed}</span> against version {live.data?.version}</span>
						<div class="seg" role="group" aria-label="View">
							<button type="button" aria-pressed={view === 'changes'} onclick={() => (view = 'changes')}>Changes</button>
							<button type="button" aria-pressed={view === 'whole'} onclick={() => (view = 'whole')}>Whole draft</button>
						</div>
					</div>
				{:else if !d.live_version}
					<span class="muted">There is no live version to compare with.</span>
				{/if}
			</div>
			{#if changes && view === 'changes'}
				<pre class="diff" aria-label="What the draft adds and removes">{#each changes as l, i (i)}<span class="l {l.sign === '+' ? 'add' : l.sign === '-' ? 'del' : ''}"><span class="sign" aria-hidden="true">{l.sign}</span>{l.text || ' '}
</span>{/each}</pre>
			{:else}
				<Yaml code={d.definition} />
			{/if}
		</section>

		{#each d.prompts as p (p.key)}
			<section class="panel">
				<div class="panel-head">
					<h3>New prompt <span class="mono">{p.key}@{p.version}</span></h3>
					{#if p.model}<span class="tag mono">{p.model}</span>{/if}
				</div>
				<div class="panel-body prompt">
					{#if p.system}
						<h4>System</h4>
						<pre>{p.system}</pre>
					{/if}
					<h4>User</h4>
					<pre>{p.user}</pre>
				</div>
			</section>
		{/each}

		{#if open && published === null}
			<div class="panel panel-body actions">
				{#if error}<p class="form-error" role="alert">{error}</p>{/if}
				{#if confirming}
					<span>Discard this draft? Nothing will be published.</span>
					<button type="button" class="btn danger" disabled={busy !== ''} onclick={discard}>{busy === 'discard' ? 'Discarding…' : 'Discard'}</button>
					<button type="button" class="btn" disabled={busy !== ''} onclick={() => (confirming = false)}>Keep it</button>
				{:else}
					<button type="button" class="btn primary" disabled={busy !== '' || stale} onclick={publish}>
						{busy === 'publish' ? 'Publishing…' : d.prompts.length > 0 ? 'Publish the workflow and its prompts' : 'Publish'}
					</button>
					<button type="button" class="btn" disabled={busy !== ''} onclick={() => (confirming = true)}>Discard</button>
					<span class="muted">Publishing makes this the live version. Runs already going stay on the version they started on.</span>
				{/if}
			</div>
		{/if}
	{/if}
</div>

<style>
	.asked {
		white-space: pre-wrap;
		font-size: 15px;
	}
	.note {
		display: grid;
		gap: 2px;
		padding: 12px 16px;
		border: 1px solid var(--line);
		border-left: 3px solid var(--idle);
		border-radius: var(--radius);
		background: var(--surface);
	}
	.note.ok {
		border-left-color: var(--ok);
	}
	.note.warn {
		border-left-color: var(--warn);
	}
	.points {
		margin: 0;
		padding-left: 16px;
		list-style: none;
		display: grid;
		gap: 8px;
	}
	.chip {
		display: inline-block;
		margin: 0 6px 4px 0;
		padding: 1px 6px;
		border: 1px solid var(--line);
		border-radius: var(--radius-s);
		background: var(--surface-2);
	}
	.tag.new {
		margin-right: 8px;
	}
	.counts {
		font-size: 12.5px;
	}
	.plus {
		color: var(--ok);
	}
	.minus {
		color: var(--fail);
	}
	.diff {
		margin: 0;
		padding: 10px 0;
		overflow-x: auto;
		font-family: var(--mono);
		font-size: 12.5px;
		line-height: 1.55;
	}
	.diff .l {
		display: block;
		padding: 0 16px 0 8px;
		white-space: pre;
	}
	.diff .sign {
		display: inline-block;
		width: 16px;
		color: var(--faint);
		user-select: none;
	}
	.diff .add {
		background: color-mix(in srgb, var(--ok) 14%, transparent);
	}
	.diff .del {
		background: color-mix(in srgb, var(--fail) 12%, transparent);
	}
	.prompt h4 {
		margin: 0 0 4px;
		font-size: 12px;
		color: var(--muted);
		text-transform: uppercase;
		letter-spacing: 0.04em;
	}
	.prompt pre {
		margin: 0 0 12px;
		white-space: pre-wrap;
		font-family: var(--mono);
		font-size: 12.5px;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 10px;
	}
	.actions .form-error {
		flex-basis: 100%;
		margin: 0;
	}
</style>
