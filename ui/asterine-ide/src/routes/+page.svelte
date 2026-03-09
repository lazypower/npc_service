<script lang="ts">
	import { NPCList, NPCEditor, GraphCanvas, ChatPanel, VoiceLibrary } from '$lib/components';
	import { selectedNpc } from '$lib/stores/npcs';
	import { currentNpcId } from '$lib/stores/session';

	// Build-time injected version
	const appVersion = __APP_VERSION__;

	// Track which view to show in the left pane
	let leftView: 'list' | 'editor' = 'list';

	// Track whether voice panel overlay is showing
	let showVoicePanel = false;

	$: if ($selectedNpc) {
		leftView = 'editor';
	}

	function showList() {
		leftView = 'list';
	}

	function toggleVoicePanel() {
		showVoicePanel = !showVoicePanel;
	}
</script>

<div class="flex h-screen flex-col bg-gray-900">
	<!-- Header -->
	<header class="flex items-center justify-between border-b border-gray-700 px-4 py-2">
		<div class="flex items-baseline gap-2">
			<h1 class="text-lg font-semibold text-gray-100">Asterine Graph Explorer</h1>
			<span class="text-xs text-gray-500">v{appVersion}</span>
		</div>
		<div class="flex items-center gap-4">
			<div class="text-sm text-gray-400">
				{#if $selectedNpc}
					Editing: {$selectedNpc.name || $selectedNpc.id}
				{:else}
					Select an NPC to begin
				{/if}
			</div>
			<button
				onclick={toggleVoicePanel}
				class="rounded px-3 py-1 text-sm font-medium {showVoicePanel
					? 'bg-indigo-600 text-white'
					: 'bg-gray-700 text-gray-300 hover:bg-gray-600'}"
			>
				Voices
			</button>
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

	<!-- Voice Library overlay panel -->
	{#if showVoicePanel}
		<!-- svelte-ignore a11y_click_events_have_key_events -->
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div
			class="fixed inset-0 z-40 bg-black/50"
			onclick={toggleVoicePanel}
		>
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div
				class="absolute right-0 top-0 h-full w-96 shadow-xl"
				onclick={(e) => e.stopPropagation()}
			>
				<div class="flex h-full flex-col">
					<div class="flex items-center justify-between border-b border-gray-700 bg-gray-800 px-4 py-3">
						<span class="text-sm font-semibold text-gray-200">Voice Library</span>
						<button
							onclick={toggleVoicePanel}
							class="text-gray-400 hover:text-gray-200"
							aria-label="Close voice library"
						>
							<svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
								<path d="M6 18L18 6M6 6l12 12" />
							</svg>
						</button>
					</div>
					<div class="flex-1 overflow-hidden">
						<VoiceLibrary />
					</div>
				</div>
			</div>
		</div>
	{/if}
</div>
