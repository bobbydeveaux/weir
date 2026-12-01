<script lang="ts">
	import { api } from '#lib/api.ts';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Time from '#lib/components/Time.svelte';
	import { shortId } from '#lib/format.ts';
	import { useQuery } from '#lib/query.svelte.ts';

	// Open drafts are what wants a decision, so they are what is shown first.
	let state = $state('open');
	const drafts = useQuery(() => api.drafts(state), { keep: true, refresh: () => 15000 });

	const states = [
		{ value: 'open', label: 'Open' },
		{ value: 'published', label: 'Published' },
		{ value: 'discarded', label: 'Discarded' },
		{ value: 'superseded', label: 'Replaced' },
		{ value: '', label: 'All' }
	];
	const tone: Record<string, string> = { open: 't-info', published: 't-ok', discarded: 't-idle', superseded: 't-idle' };
</script>

<svelte:head><title>Drafts · Weir console</title></svelte:head>

<div class="page">
	<div class="page-head">
		<div>
			<h1>Drafts</h1>
			<p class="sub">
				Workflows someone has suggested, waiting for a person to read and publish. A draft is never run, and what was saved never changes.
			</p>
		</div>
		<div class="seg" role="group" aria-label="State">
			{#each states as s (s.value)}
				<button type="button" aria-pressed={state === s.value} onclick={() => (state = s.value)}>{s.label}</button>
			{/each}
		</div>
	</div>

	{#if drafts.error && !drafts.data}
		<ErrorNote error={drafts.error} what="drafts" />
	{:else if !drafts.data}
		<div class="panel panel-body"><div class="skeleton" style="height: 160px"></div></div>
	{:else if drafts.data.length === 0}
		<div class="panel empty">
			<strong>{state === 'open' ? 'No drafts are waiting' : 'No drafts here'}</strong>
			A draft is saved with <code class="mono">POST /v1/drafts</code>, or by a chat assistant connected to
			<code class="mono">/mcp</code>.
		</div>
	{:else}
		<div class="list">
			{#each drafts.data as d (d.id)}
				<a class="panel item" href="/drafts/{d.id}">
					<div class="top">
						<span class="mono name"><span class="muted">{d.namespace}/</span>{d.name}</span>
						<span class="tag {tone[d.state] ?? ''}">{d.state === 'superseded' ? 'replaced' : d.state}</span>
						{#if d.based_on_version}
							<span class="tag">changes v{d.based_on_version}</span>
						{:else}
							<span class="tag">new workflow</span>
						{/if}
						{#if d.prompts > 0}<span class="tag">{d.prompts} new {d.prompts === 1 ? 'prompt' : 'prompts'}</span>{/if}
					</div>
					<p class="asked">{d.description}</p>
					<div class="meta muted">
						Saved by <span class="mono">{d.saved_by}</span> · <Time at={d.saved_at} /> · <span class="mono">{shortId(d.id)}</span>
					</div>
				</a>
			{/each}
		</div>
	{/if}
</div>

<style>
	.list {
		display: grid;
		gap: 10px;
	}
	.item {
		display: block;
		padding: 14px 16px;
		color: inherit;
		text-decoration: none;
	}
	.item:hover {
		border-color: var(--line-strong);
	}
	.top {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
	}
	.name {
		font-weight: 600;
		margin-right: 4px;
	}
	.asked {
		margin: 8px 0 6px;
		display: -webkit-box;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		-webkit-box-orient: vertical;
		overflow: hidden;
	}
	.meta {
		font-size: 12.5px;
	}
</style>
