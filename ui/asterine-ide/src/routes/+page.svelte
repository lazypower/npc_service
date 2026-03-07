<script lang="ts">
	import { NPCList, NPCEditor, GraphCanvas, ChatPanel } from '$lib/components';
	import { selectedNpc } from '$lib/stores/npcs';
	import { currentNpcId } from '$lib/stores/session';

	// Build-time injected version
	const appVersion = __APP_VERSION__;

	// Track which view to show in the left pane
	let leftView: 'list' | 'editor' = 'list';

	$: if ($selectedNpc) {
		leftView = 'editor';
	}

	function showList() {
		leftView = 'list';
	}
</script>

<div class="flex h-screen flex-col bg-gray-900">
	<!-- Header -->
	<header class="flex items-center justify-between border-b border-gray-700 px-4 py-2">
		<div class="flex items-baseline gap-2">
			<h1 class="text-lg font-semibold text-gray-100">Asterine Graph Explorer</h1>
			<span class="text-xs text-gray-500">v{appVersion}</span>
		</div>
		<div class="text-sm text-gray-400">
			{#if $selectedNpc}
				Editing: {$selectedNpc.name || $selectedNpc.id}
			{:else}
				Select an NPC to begin
			{/if}
		</div>
	</header>

	<!-- Main content - Three pane layout -->
	<main class="grid flex-1 grid-cols-[300px_1fr_350px] overflow-hidden">
		<!-- Left pane: NPC List + Editor -->
		<div class="flex h-full flex-col border-r border-gray-700">
			{#if leftView === 'editor' && $selectedNpc}
				<!-- Editor with back button -->
				<div class="border-b border-gray-700 px-3 py-2">
					<button
						onclick={showList}
						class="flex items-center gap-1 text-sm text-gray-400 hover:text-gray-200"
					>
						<span>&larr;</span>
						<span>Back to list</span>
					</button>
				</div>
				<div class="flex-1 overflow-hidden">
					<NPCEditor />
				</div>
			{:else}
				<NPCList />
			{/if}
		</div>

		<!-- Center pane: Graph -->
		<div class="h-full overflow-hidden border-r border-gray-700">
			<GraphCanvas />
		</div>

		<!-- Right pane: Chat -->
		<div class="h-full overflow-hidden">
			<ChatPanel />
		</div>
	</main>
</div>
