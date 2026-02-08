import { writable } from 'svelte/store';
import type { KnowledgeTier, EntityAccess } from '$lib/api/types';

/**
 * The currently active NPC's default knowledge tier.
 * When set, graph nodes will be styled based on accessibility.
 * When null, all nodes show in their default colors.
 */
export const activeNpcTier = writable<KnowledgeTier | null>(null);

/**
 * The currently active NPC's entity access whitelist.
 * When default_level is 'forbidden', only entities in this list are accessible.
 */
export const activeNpcEntities = writable<EntityAccess[]>([]);

/**
 * Set the knowledge filter to visualize which nodes an NPC can access.
 * @param tier - The NPC's default knowledge tier
 * @param entities - The NPC's entity access whitelist (used when tier is 'forbidden')
 */
export function setKnowledgeFilter(tier: KnowledgeTier, entities: EntityAccess[] = []): void {
	activeNpcTier.set(tier);
	activeNpcEntities.set(entities);
}

/**
 * Clear the knowledge filter (show all nodes in default colors).
 */
export function clearKnowledgeFilter(): void {
	activeNpcTier.set(null);
	activeNpcEntities.set([]);
}
