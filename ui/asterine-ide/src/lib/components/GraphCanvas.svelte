<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import cytoscape from 'cytoscape';
	import coseBilkent from 'cytoscape-cose-bilkent';
	import {
		allNodes,
		filteredRelations,
		graphLoading,
		graphError,
		loadGraph,
		selectNode,
		showEntities,
		showClaims,
		showNpcs,
		confidenceThreshold
	} from '$lib/stores/graph';
	import { npcList } from '$lib/stores/npcs';
	import { setNpcNodes } from '$lib/stores/graph';
	import { layoutOptions, zoomOptions } from '$lib/graph/config';
	import { allStyles } from '$lib/graph/styles';
	import type { Core } from 'cytoscape';

	let container: HTMLDivElement;
	let cy: Core | null = null;

	// Register layout extension
	cytoscape.use(coseBilkent);

	// Convert NPC list to graph nodes when it updates
	$: if ($npcList.length > 0) {
		setNpcNodes(
			$npcList.map((npc) => ({
				id: `npc-${npc.id}`,
				type: 'npc' as const,
				name: npc.name || npc.id,
				voice: npc.voice,
				tags: npc.tags
			}))
		);
	}

	// Update graph when data changes
	$: if (cy && $allNodes) {
		updateGraph();
	}

	onMount(async () => {
		await loadGraph();
		initCytoscape();
	});

	onDestroy(() => {
		if (cy) {
			cy.destroy();
			cy = null;
		}
	});

	function initCytoscape() {
		if (!container) return;

		cy = cytoscape({
			container,
			style: allStyles,
			minZoom: zoomOptions.min,
			maxZoom: zoomOptions.max,
			wheelSensitivity: zoomOptions.sensitivity,
			boxSelectionEnabled: false
		});

		cy.on('tap', 'node', (e) => {
			selectNode(e.target.id());
		});

		cy.on('tap', (e) => {
			if (e.target === cy) {
				selectNode(null);
			}
		});

		updateGraph();
	}

	function updateGraph() {
		if (!cy) return;

		// Batch updates for performance
		cy.batch(() => {
			// Remove all elements
			cy!.elements().remove();

			// Add nodes with accessible attribute as string for Cytoscape selectors
			const cyNodes = $allNodes.map((node) => ({
				data: { ...node, accessible: String(node.accessible) }
			}));

			// Add edges
			const cyEdges = $filteredRelations.map((rel) => ({
				data: {
					id: `edge-${rel.id}`,
					source: rel.source,
					target: rel.target,
					type: rel.type
				}
			}));

			cy!.add([...cyNodes, ...cyEdges]);
		});

		// Run layout
		if (cy!.nodes().length > 0) {
			cy!.layout(layoutOptions).run();
			cy!.fit(undefined, 50);
		}
	}

	function handleFit() {
		if (cy) {
			cy.fit(undefined, 50);
		}
	}

	function handleRefresh() {
		loadGraph();
	}
</script>

<div class="flex h-full flex-col bg-gray-900">
	<!-- Toolbar -->
	<div class="flex items-center justify-between border-b border-gray-700 px-3 py-2">
		<div class="flex items-center gap-4">
			<label class="flex items-center gap-1.5 text-xs text-gray-300">
				<input
					type="checkbox"
					bind:checked={$showEntities}
					class="rounded border-gray-600 bg-gray-700 text-amber-500 focus:ring-amber-500"
				/>
				Entities
			</label>
			<label class="flex items-center gap-1.5 text-xs text-gray-300">
				<input
					type="checkbox"
					bind:checked={$showClaims}
					class="rounded border-gray-600 bg-gray-700 text-gray-500 focus:ring-gray-500"
				/>
				Claims
			</label>
			<label class="flex items-center gap-1.5 text-xs text-gray-300">
				<input
					type="checkbox"
					bind:checked={$showNpcs}
					class="rounded border-gray-600 bg-gray-700 text-indigo-500 focus:ring-indigo-500"
				/>
				NPCs
			</label>
		</div>
		<div class="flex items-center gap-2">
			<label class="flex items-center gap-2 text-xs text-gray-300">
				Confidence
				<input
					type="range"
					min="0"
					max="1"
					step="0.1"
					bind:value={$confidenceThreshold}
					class="h-1 w-20 appearance-none rounded bg-gray-700"
				/>
				<span class="w-8 text-right">{$confidenceThreshold.toFixed(1)}</span>
			</label>
			<button
				onclick={handleFit}
				class="rounded bg-gray-700 px-2 py-1 text-xs text-gray-300 hover:bg-gray-600"
			>
				Fit
			</button>
			<button
				onclick={handleRefresh}
				class="rounded bg-gray-700 px-2 py-1 text-xs text-gray-300 hover:bg-gray-600"
			>
				Refresh
			</button>
		</div>
	</div>

	<!-- Canvas -->
	<div class="relative flex-1">
		{#if $graphLoading}
			<div class="absolute inset-0 flex items-center justify-center bg-gray-900/50">
				<div class="text-gray-400">Loading graph...</div>
			</div>
		{/if}
		{#if $graphError}
			<div class="absolute inset-0 flex items-center justify-center">
				<div class="text-red-400">{$graphError}</div>
			</div>
		{/if}
		<div bind:this={container} class="h-full w-full"></div>
	</div>
</div>
