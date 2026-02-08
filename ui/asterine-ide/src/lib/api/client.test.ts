import { describe, it, expect, vi, beforeEach } from 'vitest';

// Mock fetch
const mockFetch = vi.fn();
global.fetch = mockFetch;

// Import after mocking
import { listNPCs, getNPC, listEntities } from './client';

describe('API Client', () => {
	beforeEach(() => {
		mockFetch.mockClear();
	});

	describe('listNPCs', () => {
		it('returns NPC list on success', async () => {
			const mockResponse = {
				data: {
					npcs: [
						{ id: 'arkan', name: 'Arkan', voice: 'male', tags: [], has_knowledge_config: false }
					],
					total: 1
				}
			};

			mockFetch.mockResolvedValueOnce({
				ok: true,
				json: () => Promise.resolve(mockResponse)
			});

			const result = await listNPCs();

			expect(result.npcs).toHaveLength(1);
			expect(result.npcs[0].id).toBe('arkan');
		});

		it('throws on API error', async () => {
			mockFetch.mockResolvedValueOnce({
				ok: true,
				json: () =>
					Promise.resolve({
						error: { code: 'INTERNAL_ERROR', message: 'Something went wrong' }
					})
			});

			await expect(listNPCs()).rejects.toThrow('Something went wrong');
		});
	});

	describe('getNPC', () => {
		it('returns NPC detail on success', async () => {
			const mockResponse = {
				data: {
					id: 'arkan',
					name: 'Arkan',
					voice: 'male',
					tags: [],
					body: 'You are an innkeeper.',
					frontmatter: {}
				}
			};

			mockFetch.mockResolvedValueOnce({
				ok: true,
				json: () => Promise.resolve(mockResponse)
			});

			const result = await getNPC('arkan');

			expect(result.id).toBe('arkan');
			expect(result.body).toBe('You are an innkeeper.');
		});
	});

	describe('listEntities', () => {
		it('returns entities list on success', async () => {
			const mockResponse = {
				data: {
					entities: [
						{
							id: 'e001',
							type: 'entity',
							entity_type: 'group',
							canonical_name: 'Ornata',
							description: 'A lineage.'
						}
					],
					total: 1
				}
			};

			mockFetch.mockResolvedValueOnce({
				ok: true,
				json: () => Promise.resolve(mockResponse)
			});

			const result = await listEntities();

			expect(result.entities).toHaveLength(1);
			expect(result.entities[0].canonical_name).toBe('Ornata');
		});
	});
});
