import { writable, derived } from 'svelte/store';
import type {
	EntityNode,
	ClaimNode,
	Relation,
	NpcNode,
	GraphNode,
	KnowledgeTier,
	EntityAccess
} from '$lib/api/types';
import { canAccess } from '$lib/api/types';
import { listEntities, listClaims, listRelations } from '$lib/api/client';
import { activeNpcTier, activeNpcEntities } from './knowledgeFilter';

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

// Graph node with accessibility info for visualization
export type AccessibleNode = GraphNode & { accessible: boolean };

// Derived: compute minimum tier for each entity based on its claims
// Entities without claims default to 'forbidden' (most restrictive)
export const entityMinTiers = derived([entities, claims], ([$entities, $claims]) => {
	const tierLevels: Record<KnowledgeTier, number> = {
		public: 0,
		private: 1,
		insider: 2,
		secret: 3,
		forbidden: 4
	};

	const minTiers = new Map<string, KnowledgeTier>();

	// Group claims by entity (source_chunk is the entity's graph ID)
	for (const claim of $claims) {
		const entityId = claim.source_chunk;
		if (!entityId) continue;
		const claimTier = claim.tier || ('public' as KnowledgeTier);
		const currentMin = minTiers.get(entityId);

		if (!currentMin || tierLevels[claimTier] < tierLevels[currentMin]) {
			minTiers.set(entityId, claimTier);
		}
	}

	// Default entities without claims to 'forbidden'
	for (const entity of $entities) {
		if (!minTiers.has(entity.id)) {
			minTiers.set(entity.id, 'forbidden');
		}
	}

	return minTiers;
});

/**
 * Check if an entity is accessible given the NPC's tier and entity whitelist.
 * When tier is 'forbidden', only whitelisted entities are accessible.
 */
function isEntityAccessible(
	entityId: string,
	entityMinTier: KnowledgeTier,
	npcTier: KnowledgeTier,
	npcEntities: EntityAccess[]
): boolean {
	if (npcTier === 'forbidden') {
		// Whitelist mode: entity must be explicitly listed
		const entityConfig = npcEntities.find((e) => e.entity_id === entityId);
		if (!entityConfig) {
			return false;
		}
		// Use entity-specific level for tier check
		return canAccess(entityConfig.level, entityMinTier);
	}
	// Normal mode: use default_level as ceiling
	return canAccess(npcTier, entityMinTier);
}

/**
 * Check if a claim is accessible given the NPC's tier and entity whitelist.
 * When tier is 'forbidden', only claims from whitelisted entities are accessible.
 */
function isClaimAccessible(
	claim: ClaimNode,
	npcTier: KnowledgeTier,
	npcEntities: EntityAccess[]
): boolean {
	const claimTier = claim.tier || ('public' as KnowledgeTier);
	const entityId = claim.source_chunk;

	if (npcTier === 'forbidden') {
		// Whitelist mode: claim's parent entity must be explicitly listed
		if (!entityId) {
			return false;
		}
		const entityConfig = npcEntities.find((e) => e.entity_id === entityId);
		if (!entityConfig) {
			return false;
		}
		// Use entity-specific level for tier check
		return canAccess(entityConfig.level, claimTier);
	}
	// Normal mode: use default_level as ceiling
	return canAccess(npcTier, claimTier);
}

// Derived: all nodes combined with accessibility info
export const allNodes = derived(
	[
		entities,
		claims,
		npcNodes,
		showEntities,
		showClaims,
		showNpcs,
		activeNpcTier,
		activeNpcEntities,
		entityMinTiers
	],
	([
		$entities,
		$claims,
		$npcNodes,
		$showEntities,
		$showClaims,
		$showNpcs,
		$activeNpcTier,
		$activeNpcEntities,
		$entityMinTiers
	]) => {
		const nodes: AccessibleNode[] = [];

		if ($showEntities) {
			for (const entity of $entities) {
				const minTier = $entityMinTiers.get(entity.id) || ('forbidden' as KnowledgeTier);
				const accessible =
					$activeNpcTier === null
						? true
						: isEntityAccessible(entity.id, minTier, $activeNpcTier, $activeNpcEntities);
				nodes.push({ ...entity, accessible });
			}
		}

		if ($showClaims) {
			for (const claim of $claims) {
				const accessible =
					$activeNpcTier === null
						? true
						: isClaimAccessible(claim, $activeNpcTier, $activeNpcEntities);
				nodes.push({ ...claim, accessible });
			}
		}

		if ($showNpcs) {
			// NPCs are always accessible
			for (const npc of $npcNodes) {
				nodes.push({ ...npc, accessible: true });
			}
		}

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
