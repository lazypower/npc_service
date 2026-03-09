<script lang="ts">
	import { onMount } from 'svelte';
	import {
		messages,
		currentNpcId,
		isStreaming,
		streamingContent,
		connectionError,
		sendMessage,
		resetSession
	} from '$lib/stores/session';
	import { selectedNpc } from '$lib/stores/npcs';

	let inputValue = '';
	let messagesContainer: HTMLDivElement;
	let audioContext: AudioContext | null = null;
	let playingIndex: number | null = null;

	onMount(() => {
		return () => {
			if (audioContext) {
				audioContext.close();
			}
		};
	});

	async function playAudio(audioData: ArrayBuffer, index: number) {
		if (playingIndex === index) {
			// Already playing this one - stop would require tracking source, just ignore
			return;
		}
		try {
			if (!audioContext) {
				audioContext = new AudioContext();
			}
			playingIndex = index;
			const buffer = await audioContext.decodeAudioData(audioData.slice(0));
			const source = audioContext.createBufferSource();
			source.buffer = buffer;
			source.connect(audioContext.destination);
			source.onended = () => {
				playingIndex = null;
			};
			source.start();
		} catch (err) {
			console.error('Failed to play audio:', err);
			playingIndex = null;
		}
	}

	// Auto-scroll to bottom when new messages arrive
	$: if ($messages.length || $streamingContent) {
		scrollToBottom();
	}

	function scrollToBottom() {
		if (messagesContainer) {
			setTimeout(() => {
				messagesContainer.scrollTop = messagesContainer.scrollHeight;
			}, 0);
		}
	}

	function handleSubmit(e: Event) {
		e.preventDefault();
		if (!inputValue.trim() || $isStreaming) return;

		sendMessage(inputValue.trim());
		inputValue = '';
	}

	function handleKeyDown(e: KeyboardEvent) {
		if (e.key === 'Enter' && !e.shiftKey) {
			handleSubmit(e);
		}
	}
</script>

<div class="flex h-full flex-col bg-gray-800">
	<!-- Header -->
	<div class="flex items-center justify-between border-b border-gray-700 px-4 py-3">
		<div>
			{#if $currentNpcId && $selectedNpc}
				<div class="font-medium text-gray-100">Chat with {$selectedNpc.name || $currentNpcId}</div>
				<div class="text-xs text-gray-400">Session active</div>
			{:else}
				<div class="text-gray-400">No active session</div>
			{/if}
		</div>
		{#if $currentNpcId}
			<button
				onclick={resetSession}
				class="rounded bg-gray-600 px-2 py-1 text-xs text-gray-300 hover:bg-gray-500"
			>
				Reset
			</button>
		{/if}
	</div>

	<!-- Messages -->
	<div bind:this={messagesContainer} class="flex-1 overflow-y-auto p-4">
		{#if !$currentNpcId}
			<div class="flex h-full items-center justify-center text-gray-500">
				Select an NPC and click "Chat" to start
			</div>
		{:else if $messages.length === 0 && !$streamingContent}
			<div class="flex h-full items-center justify-center text-gray-500">
				Send a message to start the conversation
			</div>
		{:else}
			<div class="space-y-4">
				{#each $messages as message, i}
					<div
						class="flex {message.role === 'user' ? 'justify-end' : 'justify-start'}"
					>
						<div
							class="max-w-[80%] rounded-lg px-4 py-2 {message.role === 'user'
								? 'bg-indigo-600 text-white'
								: 'bg-gray-700 text-gray-100'}"
						>
							<div class="whitespace-pre-wrap">{message.content}</div>
							<div class="mt-1 flex items-center justify-end gap-2 text-xs opacity-50">
								{#if message.role === 'npc' && message.audioData}
									<button
										onclick={() => playAudio(message.audioData!, i)}
										class="inline-flex items-center gap-0.5 rounded px-1 py-0.5 hover:opacity-100 {playingIndex === i ? 'text-indigo-400 opacity-100' : 'opacity-60'}"
										title="Play audio"
									>
										<svg class="h-3.5 w-3.5" fill="currentColor" viewBox="0 0 24 24">
											<path d="M3 9v6h4l5 5V4L7 9H3zm13.5 3c0-1.77-1.02-3.29-2.5-4.03v8.05c1.48-.73 2.5-2.25 2.5-4.02z" />
										</svg>
									</button>
								{/if}
								{new Date(message.timestamp).toLocaleTimeString()}
							</div>
						</div>
					</div>
				{/each}

				{#if $isStreaming && $streamingContent}
					<div class="flex justify-start">
						<div class="max-w-[80%] rounded-lg bg-gray-700 px-4 py-2 text-gray-100">
							<div class="whitespace-pre-wrap">{$streamingContent}</div>
							<div class="mt-1 text-xs text-gray-400">Streaming...</div>
						</div>
					</div>
				{:else if $isStreaming}
					<div class="flex justify-start">
						<div class="rounded-lg bg-gray-700 px-4 py-2 text-gray-400">
							<span class="animate-pulse">Thinking...</span>
						</div>
					</div>
				{/if}
			</div>
		{/if}
	</div>

	<!-- Error display -->
	{#if $connectionError}
		<div class="border-t border-red-800 bg-red-900/50 px-4 py-2 text-sm text-red-300">
			{$connectionError}
		</div>
	{/if}

	<!-- Input -->
	<form onsubmit={handleSubmit} class="border-t border-gray-700 p-4">
		<div class="flex gap-2">
			<textarea
				bind:value={inputValue}
				onkeydown={handleKeyDown}
				placeholder={$currentNpcId ? 'Type a message...' : 'Start a session first...'}
				disabled={!$currentNpcId || $isStreaming}
				rows="2"
				class="flex-1 resize-none rounded bg-gray-700 px-3 py-2 text-sm text-gray-100 placeholder-gray-400 focus:outline-none focus:ring-2 focus:ring-indigo-500 disabled:opacity-50"
			></textarea>
			<button
				type="submit"
				disabled={!$currentNpcId || $isStreaming || !inputValue.trim()}
				class="self-end rounded bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
			>
				Send
			</button>
		</div>
	</form>
</div>
