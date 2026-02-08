import type {
	ApiResponse,
	NPCListResponse,
	NPCDetail,
	NPCCreateRequest,
	NPCUpdateRequest,
	EntitiesResponse,
	ClaimsResponse,
	RelationsResponse
} from './types';

// In development, Vite proxies /api to localhost:8080
// In production (static build), we're served from the same origin
const BASE_URL = '';

async function fetchJson<T>(url: string, options?: RequestInit): Promise<T> {
	const res = await fetch(url, {
		...options,
		headers: {
			'Content-Type': 'application/json',
			...options?.headers
		}
	});

	if (!res.ok) {
		const errorBody = await res.text();
		throw new Error(`HTTP ${res.status}: ${errorBody}`);
	}

	return res.json();
}

// NPC API

export async function listNPCs(): Promise<NPCListResponse> {
	const resp = await fetchJson<ApiResponse<NPCListResponse>>(`${BASE_URL}/api/v2/npcs`);
	if (resp.error) {
		throw new Error(resp.error.message);
	}
	return resp.data!;
}

export async function getNPC(id: string): Promise<NPCDetail> {
	const resp = await fetchJson<ApiResponse<NPCDetail>>(`${BASE_URL}/api/v2/npcs/${id}`);
	if (resp.error) {
		throw new Error(resp.error.message);
	}
	return resp.data!;
}

export async function createNPC(data: NPCCreateRequest): Promise<NPCDetail> {
	const resp = await fetchJson<ApiResponse<NPCDetail>>(`${BASE_URL}/api/v2/npcs`, {
		method: 'POST',
		body: JSON.stringify(data)
	});
	if (resp.error) {
		throw new Error(resp.error.message);
	}
	return resp.data!;
}

export async function updateNPC(id: string, data: NPCUpdateRequest): Promise<NPCDetail> {
	const resp = await fetchJson<ApiResponse<NPCDetail>>(`${BASE_URL}/api/v2/npcs/${id}`, {
		method: 'PATCH',
		body: JSON.stringify(data)
	});
	if (resp.error) {
		throw new Error(resp.error.message);
	}
	return resp.data!;
}

export async function deleteNPC(id: string): Promise<void> {
	const res = await fetch(`${BASE_URL}/api/v2/npcs/${id}`, {
		method: 'DELETE'
	});
	if (!res.ok && res.status !== 204) {
		const errorBody = await res.text();
		throw new Error(`HTTP ${res.status}: ${errorBody}`);
	}
}

// Graph API

export async function listEntities(): Promise<EntitiesResponse> {
	const resp = await fetchJson<ApiResponse<EntitiesResponse>>(`${BASE_URL}/api/v1/graph/entities`);
	if (resp.error) {
		throw new Error(resp.error.message);
	}
	return resp.data!;
}

export async function listClaims(): Promise<ClaimsResponse> {
	const resp = await fetchJson<ApiResponse<ClaimsResponse>>(`${BASE_URL}/api/v1/graph/claims`);
	if (resp.error) {
		throw new Error(resp.error.message);
	}
	return resp.data!;
}

export async function listRelations(): Promise<RelationsResponse> {
	const resp = await fetchJson<ApiResponse<RelationsResponse>>(
		`${BASE_URL}/api/v1/graph/relations`
	);
	if (resp.error) {
		throw new Error(resp.error.message);
	}
	return resp.data!;
}
