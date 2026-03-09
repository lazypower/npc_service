// NPC types (matching actual /api/v2/npcs responses)

export interface NPCListItem {
	id: string;
	name: string;
	voice: string;
	tags: string[];
	has_knowledge_config: boolean;
}

export interface NPCDetail {
	id: string;
	name: string;
	voice: string;
	tags: string[];
	body: string;
	frontmatter: Record<string, unknown>;
}

export interface NPCListResponse {
	npcs: NPCListItem[];
	total: number;
}

export interface NPCCreateRequest {
	id: string;
	name?: string;
	voice?: string;
	tags?: string[];
	body: string;
	knowledge?: KnowledgeConfig;
}

export interface NPCUpdateRequest {
	name?: string;
	voice?: string;
	tags?: string[];
	body?: string;
	knowledge?: KnowledgeConfig;
}

// Knowledge Access Control (KAC v1.1)

export type KnowledgeTier = 'public' | 'private' | 'insider' | 'secret' | 'forbidden';
export type Worldview = 'modern' | 'ancient' | 'timeless' | 'local' | 'blind';

export interface KnowledgeConfig {
	default_level?: KnowledgeTier;
	worldview?: Worldview;
	entities?: EntityAccess[];
	rules?: KnowledgeRule[];
}

export interface EntityAccess {
	entity_id: string;
	level: KnowledgeTier;
	allowed_facts?: string[];
	deny?: string[];
}

export interface KnowledgeRule {
	match_world?: string[];
	match_tags?: string[];
	allow?: string[];
	deny?: string[];
}

// Graph types - canonical shapes with discriminant "type" field

export interface EntityNode {
	id: string;
	type: 'entity'; // node kind discriminant
	entity_type: string; // domain category (group, faction, place, etc.)
	canonical_name: string;
	description: string;
}

export interface ClaimNode {
	id: string;
	type: 'claim'; // node kind discriminant
	text: string;
	tier: KnowledgeTier;
	confidence: number;
	source_chunk: string;
}

export interface NpcNode {
	id: string;
	type: 'npc'; // node kind discriminant
	name: string;
	voice: string;
	tags: string[];
}

export interface Relation {
	id: string;
	source: string; // node id
	target: string; // node id
	type: string; // relation kind (located_in, member_of, etc.)
	confidence?: number;
}

// Union type for Cytoscape node styling
export type GraphNode = EntityNode | ClaimNode | NpcNode;

export interface EntitiesResponse {
	entities: EntityNode[];
	total: number;
}

export interface ClaimsResponse {
	claims: ClaimNode[];
	total: number;
}

export interface RelationsResponse {
	relations: Relation[];
	total: number;
}

// Voice types

export interface VoiceInfo {
	name: string;
	has_transcript: boolean;
	file_size_bytes: number;
	used_by: string[];
}

export interface VoiceListResponse {
	voices: VoiceInfo[];
	total: number;
}

// API response envelope
export interface ApiResponse<T> {
	data?: T;
	error?: ApiError;
	meta?: ApiMeta;
}

export interface ApiError {
	code: string;
	message: string;
}

export interface ApiMeta {
	timestamp: string;
}

// WebSocket message types

export interface WSInteractRequest {
	type: 'interact.request';
	npc: string;
	session_id: string;
	message: string;
	stream_audio?: boolean;
}

export interface WSTextFrame {
	type: 'interact.text';
	delta: string;
}

export interface WSDoneFrame {
	type: 'interact.done';
}

export interface WSErrorFrame {
	type: 'error';
	code: string;
	msg: string;
}

export type WSFrame = WSTextFrame | WSDoneFrame | WSErrorFrame;

// Knowledge tier level ordering (higher = more restricted)
const TIER_LEVELS: Record<KnowledgeTier, number> = {
	public: 0,
	private: 1,
	insider: 2,
	secret: 3,
	forbidden: 4
};

/**
 * Check if an accessor with the given tier can access a fact with the given tier.
 * Higher tier levels can access lower or equal tier facts.
 */
export function canAccess(accessorTier: KnowledgeTier, factTier: KnowledgeTier): boolean {
	return TIER_LEVELS[accessorTier] >= TIER_LEVELS[factTier];
}
