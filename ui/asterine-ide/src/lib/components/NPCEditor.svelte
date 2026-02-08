<script lang="ts">
	import { selectedNpc, selectedNpcLoading, selectedNpcError, saveNpc } from '$lib/stores/npcs';
	import { startSession } from '$lib/stores/session';

	let editedBody = '';
	let editedName = '';
	let editedVoice = '';
	let isDirty = false;
	let saveError: string | null = null;

	// Track the NPC we're editing to detect changes
	let currentNpcId: string | null = null;

	$: if ($selectedNpc && $selectedNpc.id !== currentNpcId) {
		// New NPC selected - reset editor state
		currentNpcId = $selectedNpc.id;
		editedBody = $selectedNpc.body;
		editedName = $selectedNpc.name;
		editedVoice = $selectedNpc.voice;
		isDirty = false;
		saveError = null;
	}

	$: if ($selectedNpc) {
		isDirty =
			editedBody !== $selectedNpc.body ||
			editedName !== $selectedNpc.name ||
			editedVoice !== $selectedNpc.voice;
	}

	async function handleSave() {
		if (!$selectedNpc || !isDirty) return;

		saveError = null;
		try {
			await saveNpc($selectedNpc.id, {
				name: editedName,
				voice: editedVoice,
				body: editedBody
			});
			isDirty = false;
		} catch (err) {
			saveError = err instanceof Error ? err.message : 'Failed to save';
		}
	}

	function handleReset() {
		if (!$selectedNpc) return;
		editedBody = $selectedNpc.body;
		editedName = $selectedNpc.name;
		editedVoice = $selectedNpc.voice;
		isDirty = false;
		saveError = null;
	}

	function handleChat() {
		if (!$selectedNpc) return;
		startSession($selectedNpc.id);
	}
</script>

<div class="flex h-full flex-col bg-gray-800">
	{#if $selectedNpcLoading}
		<div class="flex flex-1 items-center justify-center text-gray-400">Loading NPC...</div>
	{:else if $selectedNpcError}
		<div class="flex flex-1 items-center justify-center text-red-400">{$selectedNpcError}</div>
	{:else if !$selectedNpc}
		<div class="flex flex-1 items-center justify-center text-gray-400">
			Select an NPC to edit
		</div>
	{:else}
		<!-- Header with metadata -->
		<div class="border-b border-gray-700 p-4">
			<div class="flex items-center justify-between">
				<div>
					<input
						type="text"
						bind:value={editedName}
						placeholder="Name"
						class="bg-transparent text-lg font-semibold text-gray-100 focus:outline-none focus:ring-1 focus:ring-indigo-500"
					/>
					<div class="text-sm text-gray-400">ID: {$selectedNpc.id}</div>
				</div>
				<button
					onclick={handleChat}
					class="rounded bg-emerald-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-emerald-500"
				>
					Chat
				</button>
			</div>
			<div class="mt-3 flex gap-4">
				<div>
					<label for="voice-input" class="text-xs text-gray-400">Voice</label>
					<input
						id="voice-input"
						type="text"
						bind:value={editedVoice}
						placeholder="Voice preset"
						class="mt-1 block w-32 rounded bg-gray-700 px-2 py-1 text-sm text-gray-100 focus:outline-none focus:ring-1 focus:ring-indigo-500"
					/>
				</div>
				{#if $selectedNpc.tags?.length > 0}
					<div>
						<span class="text-xs text-gray-400">Tags</span>
						<div class="mt-1 flex flex-wrap gap-1">
							{#each $selectedNpc.tags as tag}
								<span class="rounded bg-gray-700 px-2 py-0.5 text-xs text-gray-300">{tag}</span>
							{/each}
						</div>
					</div>
				{/if}
			</div>
		</div>

		<!-- Persona Editor -->
		<div class="flex-1 overflow-hidden p-4">
			<label for="persona-textarea" class="mb-2 block text-sm font-medium text-gray-300">Persona</label>
			<textarea
				id="persona-textarea"
				bind:value={editedBody}
				class="h-full w-full resize-none rounded bg-gray-900 p-3 font-mono text-sm text-gray-100 focus:outline-none focus:ring-1 focus:ring-indigo-500"
				placeholder="Enter persona instructions..."
			></textarea>
		</div>

		<!-- Save/Reset bar -->
		<div class="flex items-center justify-between border-t border-gray-700 p-4">
			{#if saveError}
				<div class="text-sm text-red-400">{saveError}</div>
			{:else if isDirty}
				<div class="text-sm text-amber-400">Unsaved changes</div>
			{:else}
				<div class="text-sm text-gray-500">No changes</div>
			{/if}
			<div class="flex gap-2">
				<button
					onclick={handleReset}
					disabled={!isDirty}
					class="rounded bg-gray-600 px-4 py-2 text-sm font-medium text-gray-200 hover:bg-gray-500 disabled:opacity-50"
				>
					Reset
				</button>
				<button
					onclick={handleSave}
					disabled={!isDirty || $selectedNpcLoading}
					class="rounded bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
				>
					Save
				</button>
			</div>
		</div>
	{/if}
</div>
