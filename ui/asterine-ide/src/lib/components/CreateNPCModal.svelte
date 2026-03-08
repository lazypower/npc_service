<script lang="ts">
	import { addNpc, selectNpc } from '$lib/stores/npcs';

	interface Props {
		open: boolean;
		onclose: () => void;
	}

	let { open, onclose }: Props = $props();

	let id = $state('');
	let name = $state('');
	let voice = $state('');
	let body = $state('');
	let error = $state<string | null>(null);
	let saving = $state(false);

	function reset() {
		id = '';
		name = '';
		voice = '';
		body = '';
		error = null;
		saving = false;
	}

	async function handleCreate() {
		if (!id.trim()) {
			error = 'ID is required';
			return;
		}

		// Validate ID format (lowercase, no spaces, alphanumeric with underscores/hyphens)
		if (!/^[a-z0-9_-]+$/.test(id)) {
			error = 'ID must be lowercase alphanumeric with underscores or hyphens only';
			return;
		}

		saving = true;
		error = null;

		try {
			const created = await addNpc({
				id: id.trim(),
				name: name.trim() || id.trim(),
				voice: voice.trim() || 'default',
				body: body.trim() || 'You are a helpful NPC.'
			});
			reset();
			onclose();
			// Select the newly created NPC
			selectNpc(created.id);
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to create NPC';
		} finally {
			saving = false;
		}
	}

	function handleCancel() {
		reset();
		onclose();
	}

	function handleBackdropClick(e: MouseEvent) {
		if (e.target === e.currentTarget) {
			handleCancel();
		}
	}

	function handleKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			handleCancel();
		}
	}
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
	<!-- Backdrop -->
	<!-- svelte-ignore a11y_click_events_have_key_events a11y_interactive_supports_focus -->
	<div
		class="fixed inset-0 z-50 flex items-center justify-center bg-black/60"
		onclick={handleBackdropClick}
		role="dialog"
		aria-modal="true"
		aria-labelledby="modal-title"
	>
		<!-- Modal -->
		<div class="w-full max-w-md rounded-lg bg-gray-800 shadow-xl">
			<!-- Header -->
			<div class="border-b border-gray-700 px-6 py-4">
				<h2 id="modal-title" class="text-lg font-semibold text-gray-100">Create New NPC</h2>
			</div>

			<!-- Body -->
			<div class="space-y-4 px-6 py-4">
				{#if error}
					<div class="rounded bg-red-900/50 px-3 py-2 text-sm text-red-300">{error}</div>
				{/if}

				<div>
					<label for="npc-id" class="mb-1 block text-sm font-medium text-gray-300">
						ID <span class="text-red-400">*</span>
					</label>
					<input
						id="npc-id"
						type="text"
						bind:value={id}
						placeholder="e.g., tavern_keeper"
						class="w-full rounded bg-gray-700 px-3 py-2 text-sm text-gray-100 placeholder-gray-400 focus:outline-none focus:ring-2 focus:ring-indigo-500"
					/>
					<p class="mt-1 text-xs text-gray-400">Lowercase, alphanumeric, underscores, hyphens</p>
				</div>

				<div>
					<label for="npc-name" class="mb-1 block text-sm font-medium text-gray-300">Name</label>
					<input
						id="npc-name"
						type="text"
						bind:value={name}
						placeholder="e.g., Barkeep Marla"
						class="w-full rounded bg-gray-700 px-3 py-2 text-sm text-gray-100 placeholder-gray-400 focus:outline-none focus:ring-2 focus:ring-indigo-500"
					/>
				</div>

				<div>
					<label for="npc-voice" class="mb-1 block text-sm font-medium text-gray-300">Voice</label>
					<input
						id="npc-voice"
						type="text"
						bind:value={voice}
						placeholder="e.g., female_1"
						class="w-full rounded bg-gray-700 px-3 py-2 text-sm text-gray-100 placeholder-gray-400 focus:outline-none focus:ring-2 focus:ring-indigo-500"
					/>
				</div>

				<div>
					<label for="npc-body" class="mb-1 block text-sm font-medium text-gray-300">
						Persona (optional)
					</label>
					<textarea
						id="npc-body"
						bind:value={body}
						rows="4"
						placeholder="Enter persona instructions..."
						class="w-full resize-none rounded bg-gray-700 px-3 py-2 font-mono text-sm text-gray-100 placeholder-gray-400 focus:outline-none focus:ring-2 focus:ring-indigo-500"
					></textarea>
				</div>
			</div>

			<!-- Footer -->
			<div class="flex justify-end gap-3 border-t border-gray-700 px-6 py-4">
				<button
					onclick={handleCancel}
					class="rounded bg-gray-600 px-4 py-2 text-sm font-medium text-gray-200 hover:bg-gray-500"
				>
					Cancel
				</button>
				<button
					onclick={handleCreate}
					disabled={saving}
					class="rounded bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
				>
					{saving ? 'Creating...' : 'Create NPC'}
				</button>
			</div>
		</div>
	</div>
{/if}
