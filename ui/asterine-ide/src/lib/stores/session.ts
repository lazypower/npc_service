import { writable, derived, get } from 'svelte/store';
import type { WSInteractRequest, WSFrame } from '$lib/api/types';

export interface Message {
	role: 'user' | 'npc';
	content: string;
	timestamp: number;
	audioData?: ArrayBuffer;
}

// Chat state
export const messages = writable<Message[]>([]);
export const currentNpcId = writable<string | null>(null);
export const sessionId = writable<string>(crypto.randomUUID());
export const isStreaming = writable(false);
export const streamingContent = writable('');
export const connectionError = writable<string | null>(null);
export const voiceEnabled = writable(false);

// WebSocket connection
let ws: WebSocket | null = null;

// Audio accumulation during streaming
let audioChunks: ArrayBuffer[] = [];

// Derived: has active session
export const hasSession = derived(
	[currentNpcId, sessionId],
	([$currentNpcId, $sessionId]) => $currentNpcId !== null && $sessionId !== null
);

// Actions

export function startSession(npcId: string): void {
	currentNpcId.set(npcId);
	sessionId.set(crypto.randomUUID());
	messages.set([]);
	connectionError.set(null);
}

export function resetSession(): void {
	if (ws) {
		ws.close();
		ws = null;
	}
	currentNpcId.set(null);
	sessionId.set(crypto.randomUUID());
	messages.set([]);
	isStreaming.set(false);
	streamingContent.set('');
	connectionError.set(null);
}

export function sendMessage(content: string): void {
	const npcId = get(currentNpcId);
	const sessId = get(sessionId);

	if (!npcId || !sessId) {
		connectionError.set('No active session');
		return;
	}

	// Add user message to history
	messages.update((msgs) => [
		...msgs,
		{
			role: 'user',
			content,
			timestamp: Date.now()
		}
	]);

	// Connect WebSocket if not connected
	if (!ws || ws.readyState !== WebSocket.OPEN) {
		connectWebSocket(npcId, sessId, content);
	} else {
		sendWSMessage(npcId, sessId, content);
	}
}

function connectWebSocket(npcId: string, sessId: string, message: string): void {
	const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
	const host = window.location.host;
	const wsUrl = `${protocol}//${host}/ws/v1`;

	ws = new WebSocket(wsUrl);
	ws.binaryType = 'arraybuffer';
	isStreaming.set(true);
	streamingContent.set('');
	audioChunks = [];

	ws.onopen = () => {
		connectionError.set(null);
		sendWSMessage(npcId, sessId, message);
	};

	ws.onmessage = (event) => {
		// Binary messages are audio frames
		if (event.data instanceof ArrayBuffer) {
			audioChunks.push(event.data);
			return;
		}
		try {
			const frame: WSFrame = JSON.parse(event.data);
			handleFrame(frame);
		} catch {
			console.error('Failed to parse WebSocket message:', event.data);
		}
	};

	ws.onerror = () => {
		connectionError.set('WebSocket connection error');
		isStreaming.set(false);
	};

	ws.onclose = () => {
		isStreaming.set(false);
	};
}

function sendWSMessage(npcId: string, sessId: string, message: string): void {
	if (!ws || ws.readyState !== WebSocket.OPEN) {
		connectionError.set('WebSocket not connected');
		return;
	}

	const request: WSInteractRequest = {
		type: 'interact.request',
		npc: npcId,
		session_id: sessId,
		message,
		stream_audio: get(voiceEnabled)
	};

	ws.send(JSON.stringify(request));
	isStreaming.set(true);
	streamingContent.set('');
	audioChunks = [];
}

function handleFrame(frame: WSFrame): void {
	switch (frame.type) {
		case 'interact.text':
			streamingContent.update((content) => content + frame.delta);
			break;
		case 'interact.done':
			finishMessage();
			break;
		case 'error':
			connectionError.set(frame.msg);
			isStreaming.set(false);
			break;
	}
}

function finishMessage(): void {
	const content = get(streamingContent);
	if (content) {
		// Combine audio chunks into a single ArrayBuffer if present
		let audioData: ArrayBuffer | undefined;
		if (audioChunks.length > 0) {
			const totalLength = audioChunks.reduce((sum, chunk) => sum + chunk.byteLength, 0);
			const combined = new Uint8Array(totalLength);
			let offset = 0;
			for (const chunk of audioChunks) {
				combined.set(new Uint8Array(chunk), offset);
				offset += chunk.byteLength;
			}
			audioData = combined.buffer;
		}
		audioChunks = [];

		const msg: Message = {
			role: 'npc',
			content,
			timestamp: Date.now(),
			audioData
		};
		messages.update((msgs) => [...msgs, msg]);

		// Auto-play audio if voice is enabled
		if (audioData && get(voiceEnabled)) {
			autoPlayAudio(audioData);
		}
	}
	isStreaming.set(false);
	streamingContent.set('');
}

let sharedAudioContext: AudioContext | null = null;

async function autoPlayAudio(audioData: ArrayBuffer): Promise<void> {
	try {
		if (!sharedAudioContext) {
			sharedAudioContext = new AudioContext();
		}
		const buffer = await sharedAudioContext.decodeAudioData(audioData.slice(0));
		const source = sharedAudioContext.createBufferSource();
		source.buffer = buffer;
		source.connect(sharedAudioContext.destination);
		source.start();
	} catch (err) {
		console.error('Auto-play audio failed:', err);
	}
}
