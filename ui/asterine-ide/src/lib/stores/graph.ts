import { writable, derived } from 'svelte/store';
import type { EntityNode, ClaimNode, Relation, NpcNode, GraphNode } from '$lib/api/types';
import { listEntities, listClaims, listRelations } from '$lib/api/client';

// Raw data stores
export const entities = writable<EntityNode[]>([]);
export const claims = writable<ClaimNode[]>([]);
export const relations = writable<Relation[]>([]);
export const npcNodes = writable<NpcNode[]>([]);

// Loading/error state
export const graphLoading = writable(false);
export const graphError = writable<string | null>(null);

// Filter controls
export const showEntities = writable(true);
export const showClaims = writable(true);
export const showNpcs = writable(true);
export const confidenceThreshold = writable(0);

// Selected node for detail panel
export const selectedNodeId = writable<string | null>(null);

// Derived: all nodes combined
export const allNodes = derived(
	[entities, claims, npcNodes, showEntities, showClaims, showNpcs],
	([$entities, $claims, $npcNodes, $showEntities, $showClaims, $showNpcs]) => {
		const nodes: GraphNode[] = [];
		if ($showEntities) nodes.push(...$entities);
		if ($showClaims) nodes.push(...$claims);
		if ($showNpcs) nodes.push(...$npcNodes);
		return nodes;
	}
);

// Derived: filtered relations (only show edges where both nodes are visible)
export const filteredRelations = derived(
	[relations, allNodes, confidenceThreshold],
	([$relations, $allNodes, $confidenceThreshold]) => {
		const nodeIds = new Set($allNodes.map((n) => n.id));
		return $relations.filter(
			(r) =>
				nodeIds.has(r.source) &&
				nodeIds.has(r.target) &&
				(r.confidence ?? 1) >= $confidenceThreshold
		);
	}
);

// Derived: get node by ID
export const selectedNode = derived([allNodes, selectedNodeId], ([$allNodes, $selectedNodeId]) => {
	if (!$selectedNodeId) return null;
	return $allNodes.find((n) => n.id === $selectedNodeId) ?? null;
});

// Actions

export async function loadGraph(): Promise<void> {
	graphLoading.set(true);
	graphError.set(null);

	try {
		const [entitiesRes, claimsRes, relationsRes] = await Promise.all([
			listEntities(),
			listClaims(),
			listRelations()
		]);

		// Add the discriminant type field if not present
		entities.set(entitiesRes.entities.map((e) => ({ ...e, type: 'entity' as const })));
		claims.set(claimsRes.claims.map((c) => ({ ...c, type: 'claim' as const })));
		relations.set(relationsRes.relations);
	} catch (err) {
		graphError.set(err instanceof Error ? err.message : 'Failed to load graph data');
	} finally {
		graphLoading.set(false);
	}
}

export function selectNode(id: string | null): void {
	selectedNodeId.set(id);
}

// Add NPC nodes from the NPC list (called when NPCs are loaded)
export function setNpcNodes(npcs: NpcNode[]): void {
	npcNodes.set(npcs);
}
