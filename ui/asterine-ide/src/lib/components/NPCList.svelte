<script lang="ts">
	import {
		filteredNpcList,
		npcListLoading,
		npcListError,
		searchQuery,
		selectedNpcId,
		selectNpc,
		loadNpcList
	} from '$lib/stores/npcs';
	import { onMount } from 'svelte';
	import CreateNPCModal from './CreateNPCModal.svelte';

	let showCreateModal = $state(false);

	onMount(() => {
		loadNpcList();
	});

	function handleSelect(id: string) {
		selectNpc(id);
	}
</script>

<div class="flex h-full flex-col bg-gray-800">
	<!-- Header -->
	<div class="border-b border-gray-700 p-3">
		<h2 class="mb-2 text-sm font-semibold text-gray-300">NPCs</h2>
		<input
			type="text"
			placeholder="Search..."
			bind:value={$searchQuery}
			class="w-full rounded bg-gray-700 px-3 py-1.5 text-sm text-gray-100 placeholder-gray-400 focus:outline-none focus:ring-2 focus:ring-indigo-500"
		/>
	</div>

	<!-- List -->
	<div class="flex-1 overflow-y-auto">
		{#if $npcListLoading}
			<div class="p-4 text-center text-sm text-gray-400">Loading...</div>
		{:else if $npcListError}
			<div class="p-4 text-center text-sm text-red-400">{$npcListError}</div>
		{:else if $filteredNpcList.length === 0}
			<div class="p-4 text-center text-sm text-gray-400">No NPCs found</div>
		{:else}
			{#each $filteredNpcList as npc (npc.id)}
				<button
					class="w-full border-b border-gray-700 p-3 text-left transition-colors hover:bg-gray-700"
					class:bg-gray-700={$selectedNpcId === npc.id}
					onclick={() => handleSelect(npc.id)}
				>
					<div class="font-medium text-gray-100">{npc.name || npc.id}</div>
					<div class="mt-1 flex items-center gap-2 text-xs text-gray-400">
						<span class="rounded bg-gray-600 px-1.5 py-0.5">{npc.id}</span>
						{#if npc.voice}
							<span>{npc.voice}</span>
						{/if}
					</div>
					{#if npc.tags?.length > 0}
						<div class="mt-1.5 flex flex-wrap gap-1">
							{#each npc.tags.slice(0, 3) as tag}
								<span class="rounded bg-indigo-900/50 px-1.5 py-0.5 text-xs text-indigo-300">
									{tag}
								</span>
							{/each}
							{#if npc.tags.length > 3}
								<span class="text-xs text-gray-500">+{npc.tags.length - 3}</span>
							{/if}
						</div>
					{/if}
					{#if npc.has_knowledge_config}
						<div class="mt-1 text-xs text-amber-400">Has knowledge config</div>
					{/if}
				</button>
			{/each}
		{/if}
	</div>

	<!-- Footer -->
	<div class="border-t border-gray-700 p-3">
		<button
			class="w-full rounded bg-indigo-600 px-3 py-2 text-sm font-medium text-white hover:bg-indigo-500"
			onclick={() => (showCreateModal = true)}
		>
			+ New NPC
		</button>
	</div>
</div>

<CreateNPCModal open={showCreateModal} onclose={() => (showCreateModal = false)} />
