<script lang="ts">
	import { onMount } from 'svelte';
	import { selectedNpc, selectedNpcLoading, selectedNpcError, saveNpc } from '$lib/stores/npcs';
	import { startSession } from '$lib/stores/session';
	import { setKnowledgeFilter, clearKnowledgeFilter } from '$lib/stores/knowledgeFilter';
	import { listVoices } from '$lib/api/client';
	import type { KnowledgeTier, Worldview, KnowledgeConfig, VoiceInfo } from '$lib/api/types';

	// Tier options with descriptions
	const TIER_OPTIONS: { value: KnowledgeTier; label: string; desc: string }[] = [
		{ value: 'public', label: 'Public', desc: 'Common knowledge anyone would know' },
		{ value: 'private', label: 'Private', desc: 'Less known, personal information' },
		{ value: 'insider', label: 'Insider', desc: 'Faction or group secrets' },
		{ value: 'secret', label: 'Secret', desc: 'Deep secrets, closely guarded' },
		{ value: 'forbidden', label: 'Forbidden', desc: 'Knows nothing unless explicitly listed' }
	];

	// Worldview options with descriptions
	const WORLDVIEW_OPTIONS: { value: Worldview; label: string; desc: string }[] = [
		{ value: 'modern', label: 'Modern', desc: 'Sees the full knowledge graph (default)' },
		{ value: 'ancient', label: 'Ancient', desc: 'Historical/pre-modern facts only' },
		{ value: 'timeless', label: 'Timeless', desc: 'Structural, non-event facts' },
		{ value: 'local', label: 'Local', desc: "Facts tied to NPC's region" },
		{ value: 'blind', label: 'Blind', desc: 'No graph facts unless entities explicitly listed' }
	];

	let availableVoices = $state<VoiceInfo[]>([]);

	let editedBody = $state('');
	let editedName = $state('');
	let editedVoice = $state('');
	let editedVoiceSpeed = $state(1.0);
	let editedVoicePitch = $state(0);
	let editedDefaultLevel = $state<KnowledgeTier>('public');
	let editedWorldview = $state<Worldview>('modern');
	let isDirty = $state(false);
	let saveError = $state<string | null>(null);
	let showKnowledgeInfo = $state(false);
	let tooltipPosition = $state({ top: 0, left: 0 });
	let helpButtonRef: HTMLButtonElement | null = $state(null);

	onMount(() => {
		listVoices()
			.then((resp) => {
				availableVoices = resp.voices;
			})
			.catch((err) => {
				console.error('Failed to load voices:', err);
			});
	});

	// Track the NPC we're editing to detect changes
	let currentNpcId = $state<string | null>(null);

	function showTooltip() {
		if (helpButtonRef) {
			const rect = helpButtonRef.getBoundingClientRect();
			tooltipPosition = {
				top: rect.top,
				left: rect.right + 8
			};
		}
		showKnowledgeInfo = true;
	}

	function hideTooltip() {
		showKnowledgeInfo = false;
	}

	// Original values for dirty checking
	let originalBody = '';
	let originalName = '';
	let originalVoice = '';
	let originalVoiceSpeed = 1.0;
	let originalVoicePitch = 0;
	let originalDefaultLevel: KnowledgeTier = 'public';
	let originalWorldview: Worldview = 'modern';

	// Extract knowledge config from frontmatter
	function getKnowledgeConfig(frontmatter: Record<string, unknown>): KnowledgeConfig {
		const knowledge = frontmatter?.knowledge as KnowledgeConfig | undefined;
		return knowledge || {};
	}

	$effect(() => {
		if ($selectedNpc && $selectedNpc.id !== currentNpcId) {
			// New NPC selected - reset editor state
			currentNpcId = $selectedNpc.id;
			const knowledge = getKnowledgeConfig($selectedNpc.frontmatter);
			const fm = $selectedNpc.frontmatter || {};

			editedBody = $selectedNpc.body;
			editedName = $selectedNpc.name;
			editedVoice = $selectedNpc.voice;
			editedVoiceSpeed = typeof fm.voice_speed === 'number' ? fm.voice_speed : 1.0;
			editedVoicePitch = typeof fm.voice_pitch === 'number' ? fm.voice_pitch : 0;
			editedDefaultLevel = knowledge.default_level || 'public';
			editedWorldview = knowledge.worldview || 'modern';

			// Store originals for dirty checking
			originalBody = $selectedNpc.body;
			originalName = $selectedNpc.name;
			originalVoice = $selectedNpc.voice;
			originalVoiceSpeed = editedVoiceSpeed;
			originalVoicePitch = editedVoicePitch;
			originalDefaultLevel = knowledge.default_level || 'public';
			originalWorldview = knowledge.worldview || 'modern';

			isDirty = false;
			saveError = null;
		}
	});

	$effect(() => {
		if ($selectedNpc) {
			isDirty =
				editedBody !== originalBody ||
				editedName !== originalName ||
				editedVoice !== originalVoice ||
				editedVoiceSpeed !== originalVoiceSpeed ||
				editedVoicePitch !== originalVoicePitch ||
				editedDefaultLevel !== originalDefaultLevel ||
				editedWorldview !== originalWorldview;
		}
	});

	// Sync knowledge tier and entities to graph filter for visualization
	$effect(() => {
		if ($selectedNpc) {
			const knowledge = getKnowledgeConfig($selectedNpc.frontmatter);
			setKnowledgeFilter(editedDefaultLevel, knowledge.entities || []);
		} else {
			clearKnowledgeFilter();
		}
	});

	async function handleSave() {
		if (!$selectedNpc || !isDirty) return;

		saveError = null;
		try {
			// Build knowledge config, preserving existing entities/rules
			const existingKnowledge = getKnowledgeConfig($selectedNpc.frontmatter);
			const knowledge: KnowledgeConfig = {
				...existingKnowledge,
				default_level: editedDefaultLevel,
				worldview: editedWorldview
			};

			await saveNpc($selectedNpc.id, {
				name: editedName,
				voice: editedVoice,
				body: editedBody,
				knowledge
			});

			// Update originals after successful save
			originalBody = editedBody;
			originalName = editedName;
			originalVoice = editedVoice;
			originalVoiceSpeed = editedVoiceSpeed;
			originalVoicePitch = editedVoicePitch;
			originalDefaultLevel = editedDefaultLevel;
			originalWorldview = editedWorldview;

			isDirty = false;
		} catch (err) {
			saveError = err instanceof Error ? err.message : 'Failed to save';
		}
	}

	function handleReset() {
		if (!$selectedNpc) return;
		editedBody = originalBody;
		editedName = originalName;
		editedVoice = originalVoice;
		editedVoiceSpeed = originalVoiceSpeed;
		editedVoicePitch = originalVoicePitch;
		editedDefaultLevel = originalDefaultLevel;
		editedWorldview = originalWorldview;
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
			<div class="mt-3 flex flex-wrap gap-4">
				<div>
					<label for="voice-select" class="text-xs text-gray-400">Voice</label>
					<select
						id="voice-select"
						bind:value={editedVoice}
						class="mt-1 block w-40 rounded bg-gray-700 px-2 py-1.5 text-sm text-gray-100 focus:outline-none focus:ring-1 focus:ring-indigo-500"
					>
						<option value="">None - TTS disabled</option>
						{#each availableVoices as voice}
							<option value={voice.name}>{voice.name}</option>
						{/each}
					</select>
				</div>
				<div>
					<label for="voice-speed" class="text-xs text-gray-400">Speed: {editedVoiceSpeed.toFixed(1)}x</label>
					<input
						id="voice-speed"
						type="range"
						min="0.5"
						max="2.0"
						step="0.1"
						bind:value={editedVoiceSpeed}
						class="mt-1 block w-28 accent-indigo-500"
					/>
				</div>
				<div>
					<label for="voice-pitch" class="text-xs text-gray-400">Pitch: {editedVoicePitch} st</label>
					<input
						id="voice-pitch"
						type="range"
						min="-6"
						max="6"
						step="1"
						bind:value={editedVoicePitch}
						class="mt-1 block w-28 accent-indigo-500"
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

		<!-- Knowledge Configuration -->
		<div class="border-b border-gray-700 p-4">
			<div class="mb-3 flex items-center gap-2">
				<span class="text-sm font-medium text-gray-300">Knowledge Access</span>
				<button
					bind:this={helpButtonRef}
					type="button"
					class="flex h-5 w-5 items-center justify-center rounded-full bg-gray-600 text-xs text-gray-300 hover:bg-gray-500 hover:text-white"
					onmouseenter={showTooltip}
					onmouseleave={hideTooltip}
					onfocus={showTooltip}
					onblur={hideTooltip}
					aria-label="Knowledge configuration help"
				>
					?
				</button>
			</div>
			<div class="flex flex-wrap gap-4">
				<div>
					<label for="default-level" class="text-xs text-gray-400">Default Level</label>
					<select
						id="default-level"
						bind:value={editedDefaultLevel}
						class="mt-1 block w-36 rounded bg-gray-700 px-2 py-1.5 text-sm text-gray-100 focus:outline-none focus:ring-1 focus:ring-indigo-500"
					>
						{#each TIER_OPTIONS as opt}
							<option value={opt.value} title={opt.desc}>{opt.label}</option>
						{/each}
					</select>
				</div>
				<div>
					<label for="worldview" class="text-xs text-gray-400">Worldview</label>
					<select
						id="worldview"
						bind:value={editedWorldview}
						class="mt-1 block w-36 rounded bg-gray-700 px-2 py-1.5 text-sm text-gray-100 focus:outline-none focus:ring-1 focus:ring-indigo-500"
					>
						{#each WORLDVIEW_OPTIONS as opt}
							<option value={opt.value} title={opt.desc}>{opt.label}</option>
						{/each}
					</select>
				</div>
			</div>
		</div>

		<!-- Persona Editor -->
		<div class="flex-1 overflow-hidden p-4">
			<label for="persona-textarea" class="mb-2 block text-sm font-medium text-gray-300"
				>Persona</label
			>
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

{#if showKnowledgeInfo}
	<div
		class="fixed z-50 w-72 rounded-lg bg-gray-900 p-3 text-xs text-gray-300 shadow-xl ring-1 ring-gray-700"
		style="top: {tooltipPosition.top}px; left: {tooltipPosition.left}px;"
		data-testid="knowledge-tooltip"
	>
		<p class="mb-2 font-medium text-gray-100">Knowledge Access Control (KAC)</p>
		<p class="mb-2">
			<strong>Default Level</strong> sets the tier ceiling for all entities. Higher tiers
			see more restricted facts.
		</p>
		<p class="mb-2">
			<strong>Worldview</strong> defines the scope of the knowledge graph this NPC can
			access.
		</p>
		<p class="border-t border-gray-700 pt-2">
			<strong>Per-Entity Access:</strong> To grant/deny access to specific entities, edit
			the NPC's YAML frontmatter directly and add an <code class="rounded bg-gray-800 px-1">entities</code> list
			under the <code class="rounded bg-gray-800 px-1">knowledge</code> block.
		</p>
	</div>
{/if}
