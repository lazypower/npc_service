<script lang="ts">
	import { onMount } from 'svelte';
	import { listVoices, deleteVoice, previewVoice, uploadVoice } from '$lib/api/client';
	import type { VoiceInfo } from '$lib/api/types';

	let voices = $state<VoiceInfo[]>([]);
	let loading = $state(true);
	let error = $state<string | null>(null);

	// Upload form state
	let uploadName = $state('');
	let uploadFile = $state<File | null>(null);
	let uploadTranscript = $state('');
	let uploading = $state(false);
	let uploadError = $state<string | null>(null);

	// Playback state
	let playingVoice = $state<string | null>(null);

	// Delete confirmation
	let confirmDelete = $state<string | null>(null);

	let audioContext: AudioContext | null = null;
	let currentSource: AudioBufferSourceNode | null = null;

	onMount(() => {
		loadVoices();
		return () => {
			if (audioContext) {
				audioContext.close();
			}
		};
	});

	async function loadVoices() {
		loading = true;
		error = null;
		try {
			const resp = await listVoices();
			voices = resp.voices;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load voices';
		} finally {
			loading = false;
		}
	}

	async function handlePreview(name: string) {
		if (playingVoice === name) {
			// Stop current playback
			if (currentSource) {
				currentSource.stop();
				currentSource = null;
			}
			playingVoice = null;
			return;
		}

		try {
			playingVoice = name;
			if (!audioContext) {
				audioContext = new AudioContext();
			}

			// Stop any existing playback
			if (currentSource) {
				currentSource.stop();
				currentSource = null;
			}

			const wavData = await previewVoice(name);
			const audioBuffer = await audioContext.decodeAudioData(wavData);

			const source = audioContext.createBufferSource();
			source.buffer = audioBuffer;
			source.connect(audioContext.destination);
			source.onended = () => {
				playingVoice = null;
				currentSource = null;
			};
			source.start();
			currentSource = source;
		} catch (err) {
			console.error('Failed to preview voice:', err);
			playingVoice = null;
		}
	}

	async function handleDelete(name: string) {
		if (confirmDelete !== name) {
			confirmDelete = name;
			return;
		}
		try {
			await deleteVoice(name);
			confirmDelete = null;
			await loadVoices();
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to delete voice';
		}
	}

	function cancelDelete() {
		confirmDelete = null;
	}

	function handleFileSelect(event: Event) {
		const input = event.target as HTMLInputElement;
		if (input.files && input.files.length > 0) {
			uploadFile = input.files[0];
		}
	}

	async function handleUpload() {
		if (!uploadName.trim() || !uploadFile) return;

		uploading = true;
		uploadError = null;
		try {
			await uploadVoice(uploadName.trim(), uploadFile, uploadTranscript.trim() || undefined);
			// Reset form
			uploadName = '';
			uploadFile = null;
			uploadTranscript = '';
			// Reset file input
			const fileInput = document.getElementById('voice-file-input') as HTMLInputElement;
			if (fileInput) fileInput.value = '';
			await loadVoices();
		} catch (err) {
			uploadError = err instanceof Error ? err.message : 'Failed to upload voice';
		} finally {
			uploading = false;
		}
	}

	function formatFileSize(bytes: number): string {
		if (bytes < 1024) return bytes + ' B';
		if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
		return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
	}
</script>

<div class="flex h-full flex-col bg-gray-800">
	<!-- Header -->
	<div class="border-b border-gray-700 p-4">
		<h2 class="text-sm font-semibold text-gray-300">Voice Library</h2>
		<p class="mt-1 text-xs text-gray-500">{voices.length} voice{voices.length !== 1 ? 's' : ''} loaded</p>
	</div>

	{#if loading}
		<div class="flex flex-1 items-center justify-center text-gray-400">Loading voices...</div>
	{:else if error}
		<div class="flex flex-1 flex-col items-center justify-center gap-2 p-4">
			<div class="text-sm text-red-400">{error}</div>
			<button
				onclick={loadVoices}
				class="rounded bg-gray-600 px-3 py-1 text-xs text-gray-300 hover:bg-gray-500"
			>
				Retry
			</button>
		</div>
	{:else}
		<!-- Voice list -->
		<div class="flex-1 overflow-y-auto">
			{#if voices.length === 0}
				<div class="flex h-32 items-center justify-center text-sm text-gray-500">
					No voices yet. Upload one below.
				</div>
			{:else}
				<div class="divide-y divide-gray-700">
					{#each voices as voice}
						<div class="flex items-center justify-between p-3 hover:bg-gray-750">
							<div class="min-w-0 flex-1">
								<div class="flex items-center gap-2">
									<span class="text-sm font-medium text-gray-100">{voice.name}</span>
									{#if voice.has_transcript}
										<span class="rounded bg-gray-700 px-1.5 py-0.5 text-[10px] text-gray-400">transcript</span>
									{/if}
								</div>
								<div class="mt-0.5 text-xs text-gray-500">
									{formatFileSize(voice.file_size_bytes)}
									{#if voice.used_by.length > 0}
										<span class="ml-2">Used by: {voice.used_by.join(', ')}</span>
									{/if}
								</div>
							</div>
							<div class="ml-2 flex items-center gap-1">
								<!-- Preview button -->
								<button
									onclick={() => handlePreview(voice.name)}
									class="rounded p-1.5 text-gray-400 hover:bg-gray-600 hover:text-gray-200"
									title={playingVoice === voice.name ? 'Stop' : 'Preview'}
								>
									{#if playingVoice === voice.name}
										<svg class="h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
											<rect x="6" y="4" width="4" height="16" />
											<rect x="14" y="4" width="4" height="16" />
										</svg>
									{:else}
										<svg class="h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
											<path d="M8 5v14l11-7z" />
										</svg>
									{/if}
								</button>
								<!-- Delete button -->
								{#if confirmDelete === voice.name}
									<button
										onclick={() => handleDelete(voice.name)}
										class="rounded bg-red-600 px-2 py-1 text-xs text-white hover:bg-red-500"
									>
										Confirm
									</button>
									<button
										onclick={cancelDelete}
										class="rounded bg-gray-600 px-2 py-1 text-xs text-gray-300 hover:bg-gray-500"
									>
										Cancel
									</button>
								{:else}
									<button
										onclick={() => handleDelete(voice.name)}
										class="rounded p-1.5 text-gray-400 hover:bg-gray-600 hover:text-red-400"
										title="Delete"
									>
										<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
											<path d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
										</svg>
									</button>
								{/if}
							</div>
						</div>
					{/each}
				</div>
			{/if}
		</div>

		<!-- Upload form -->
		<div class="border-t border-gray-700 p-4">
			<h3 class="mb-3 text-xs font-semibold uppercase text-gray-400">Upload Voice</h3>
			{#if uploadError}
				<div class="mb-2 text-xs text-red-400">{uploadError}</div>
			{/if}
			<div class="space-y-2">
				<input
					type="text"
					bind:value={uploadName}
					placeholder="Voice name"
					class="block w-full rounded bg-gray-700 px-2 py-1.5 text-sm text-gray-100 placeholder-gray-400 focus:outline-none focus:ring-1 focus:ring-indigo-500"
				/>
				<input
					id="voice-file-input"
					type="file"
					accept=".wav"
					onchange={handleFileSelect}
					class="block w-full text-xs text-gray-400 file:mr-2 file:rounded file:border-0 file:bg-gray-600 file:px-2 file:py-1 file:text-xs file:text-gray-300 hover:file:bg-gray-500"
				/>
				<textarea
					bind:value={uploadTranscript}
					placeholder="Transcript (optional)"
					rows="2"
					class="block w-full resize-none rounded bg-gray-700 px-2 py-1.5 text-sm text-gray-100 placeholder-gray-400 focus:outline-none focus:ring-1 focus:ring-indigo-500"
				></textarea>
				<button
					onclick={handleUpload}
					disabled={!uploadName.trim() || !uploadFile || uploading}
					class="w-full rounded bg-indigo-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
				>
					{uploading ? 'Uploading...' : 'Upload'}
				</button>
			</div>
		</div>
	{/if}
</div>
