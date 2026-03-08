import { writable, derived } from 'svelte/store';
import type { NPCListItem, NPCDetail } from '$lib/api/types';
import { listNPCs, getNPC, createNPC, updateNPC, deleteNPC } from '$lib/api/client';
import type { NPCCreateRequest, NPCUpdateRequest } from '$lib/api/types';

// Store for NPC list
export const npcList = writable<NPCListItem[]>([]);
export const npcListLoading = writable(false);
export const npcListError = writable<string | null>(null);

// Currently selected NPC
export const selectedNpcId = writable<string | null>(null);
export const selectedNpc = writable<NPCDetail | null>(null);
export const selectedNpcLoading = writable(false);
export const selectedNpcError = writable<string | null>(null);

// Search/filter state
export const searchQuery = writable('');

// Derived: filtered NPC list
export const filteredNpcList = derived([npcList, searchQuery], ([$npcList, $searchQuery]) => {
	if (!$searchQuery.trim()) {
		return $npcList;
	}
	const query = $searchQuery.toLowerCase();
	return $npcList.filter(
		(npc) =>
			npc.id.toLowerCase().includes(query) ||
			npc.name?.toLowerCase().includes(query) ||
			npc.tags?.some((tag) => tag.toLowerCase().includes(query))
	);
});

// Actions

export async function loadNpcList(): Promise<void> {
	npcListLoading.set(true);
	npcListError.set(null);
	try {
		const response = await listNPCs();
		npcList.set(response.npcs);
	} catch (err) {
		npcListError.set(err instanceof Error ? err.message : 'Failed to load NPCs');
	} finally {
		npcListLoading.set(false);
	}
}

export async function selectNpc(id: string): Promise<void> {
	selectedNpcId.set(id);
	selectedNpcLoading.set(true);
	selectedNpcError.set(null);
	try {
		const npc = await getNPC(id);
		selectedNpc.set(npc);
	} catch (err) {
		selectedNpcError.set(err instanceof Error ? err.message : 'Failed to load NPC');
		selectedNpc.set(null);
	} finally {
		selectedNpcLoading.set(false);
	}
}

export function clearSelection(): void {
	selectedNpcId.set(null);
	selectedNpc.set(null);
	selectedNpcError.set(null);
}

export async function saveNpc(id: string, data: NPCUpdateRequest): Promise<void> {
	selectedNpcLoading.set(true);
	selectedNpcError.set(null);
	try {
		const updated = await updateNPC(id, data);
		selectedNpc.set(updated);
		// Refresh list to reflect changes
		await loadNpcList();
	} catch (err) {
		selectedNpcError.set(err instanceof Error ? err.message : 'Failed to save NPC');
		throw err;
	} finally {
		selectedNpcLoading.set(false);
	}
}

export async function addNpc(data: NPCCreateRequest): Promise<NPCDetail> {
	npcListLoading.set(true);
	npcListError.set(null);
	try {
		const created = await createNPC(data);
		await loadNpcList();
		return created;
	} catch (err) {
		npcListError.set(err instanceof Error ? err.message : 'Failed to create NPC');
		throw err;
	} finally {
		npcListLoading.set(false);
	}
}

export async function removeNpc(id: string): Promise<void> {
	npcListLoading.set(true);
	npcListError.set(null);
	try {
		await deleteNPC(id);
		// Clear selection if we deleted the selected NPC
		selectedNpcId.update((current) => (current === id ? null : current));
		if (selectedNpcId === null) {
			selectedNpc.set(null);
		}
		await loadNpcList();
	} catch (err) {
		npcListError.set(err instanceof Error ? err.message : 'Failed to delete NPC');
		throw err;
	} finally {
		npcListLoading.set(false);
	}
}
