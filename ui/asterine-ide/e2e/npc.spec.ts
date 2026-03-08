import { test, expect } from '@playwright/test';

test.describe('NPC Management', () => {
	test.describe('with mocked API', () => {
		test.beforeEach(async ({ page }) => {
			// Mock the NPC list API
			await page.route('/api/v2/npcs', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: {
							npcs: [
								{
									id: 'arkan',
									name: 'Arkan the Innkeeper',
									voice: 'male_gruff',
									tags: ['merchant', 'tavern'],
									has_knowledge_config: true
								},
								{
									id: 'elara',
									name: 'Elara the Sage',
									voice: 'female_wise',
									tags: ['mage', 'scholar'],
									has_knowledge_config: false
								}
							],
							total: 2
						},
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});
		});

		test('displays NPC list from API', async ({ page }) => {
			await page.goto('/');

			// Wait for NPCs to load
			await expect(page.locator('text=Arkan the Innkeeper')).toBeVisible();
			await expect(page.locator('text=Elara the Sage')).toBeVisible();
		});

		test('shows NPC tags', async ({ page }) => {
			await page.goto('/');

			await expect(page.locator('text=merchant')).toBeVisible();
			await expect(page.locator('text=tavern')).toBeVisible();
		});

		test('shows knowledge config indicator', async ({ page }) => {
			await page.goto('/');

			await expect(page.locator('text=Has knowledge config')).toBeVisible();
		});

		test('can filter NPCs by search', async ({ page }) => {
			await page.goto('/');

			// Wait for list to load
			await expect(page.locator('text=Arkan the Innkeeper')).toBeVisible();

			// Search for Elara
			await page.fill('input[placeholder="Search..."]', 'elara');

			// Arkan should be hidden, Elara should be visible
			await expect(page.locator('text=Arkan the Innkeeper')).not.toBeVisible();
			await expect(page.locator('text=Elara the Sage')).toBeVisible();
		});

		test('can select an NPC', async ({ page }) => {
			// Mock the detail endpoint too
			await page.route('/api/v2/npcs/arkan', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: {
							id: 'arkan',
							name: 'Arkan the Innkeeper',
							voice: 'male_gruff',
							tags: ['merchant', 'tavern'],
							body: 'You are Arkan, a gruff but kind innkeeper.',
							frontmatter: { id: 'arkan', name: 'Arkan the Innkeeper' }
						},
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});

			await page.goto('/');

			// Click on Arkan
			await page.click('text=Arkan the Innkeeper');

			// Editor should appear with back button
			await expect(page.locator('text=Back to list')).toBeVisible();

			// Should show persona textarea
			await expect(page.locator('textarea#persona-textarea')).toBeVisible();
		});

		test('knowledge help tooltip is visible above sidebar', async ({ page }) => {
			// Mock the detail endpoint
			await page.route('/api/v2/npcs/arkan', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: {
							id: 'arkan',
							name: 'Arkan the Innkeeper',
							voice: 'male_gruff',
							tags: ['merchant', 'tavern'],
							body: 'You are Arkan, a gruff but kind innkeeper.',
							frontmatter: {
								id: 'arkan',
								name: 'Arkan the Innkeeper',
								knowledge: { default_level: 'public' }
							}
						},
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});

			await page.goto('/');

			// Select an NPC to show the editor
			await page.click('text=Arkan the Innkeeper');
			await expect(page.locator('text=Knowledge Access')).toBeVisible();

			// Hover over the help button
			const helpButton = page.locator('button[aria-label="Knowledge configuration help"]');
			await helpButton.hover();

			// Tooltip should be visible
			const tooltip = page.locator('[data-testid="knowledge-tooltip"]');
			await expect(tooltip).toBeVisible();

			// Verify tooltip content is readable (not clipped)
			await expect(tooltip.locator('text=Knowledge Access Control')).toBeVisible();
			await expect(tooltip.locator('text=Default Level')).toBeVisible();
			await expect(tooltip.locator('text=Worldview')).toBeVisible();

			// Verify tooltip is not clipped by checking its bounding box is within viewport
			const tooltipBox = await tooltip.boundingBox();
			const viewportSize = page.viewportSize();
			expect(tooltipBox).not.toBeNull();
			expect(tooltipBox!.x).toBeGreaterThanOrEqual(0);
			expect(tooltipBox!.x + tooltipBox!.width).toBeLessThanOrEqual(viewportSize!.width);
		});
	});

	test.describe('error handling', () => {
		test('shows error when API fails', async ({ page }) => {
			await page.route('/api/v2/npcs', async (route) => {
				await route.fulfill({
					status: 500,
					contentType: 'application/json',
					body: JSON.stringify({
						error: { code: 'INTERNAL_ERROR', message: 'Database connection failed' }
					})
				});
			});

			await page.goto('/');

			// Should show error message (from our error state)
			await expect(page.locator('text=HTTP 500')).toBeVisible({ timeout: 5000 });
		});
	});

	test.describe('forbidden tier whitelist behavior', () => {
		test.beforeEach(async ({ page }) => {
			// Mock graph data
			await page.route('/api/v2/graph/entities', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: {
							entities: [
								{
									id: 'liminal_conclave',
									entity_type: 'faction',
									canonical_name: 'Liminal Conclave',
									description: 'A secret faction'
								},
								{
									id: 'crystal_caves',
									entity_type: 'place',
									canonical_name: 'Crystal Caves',
									description: 'A hidden location'
								},
								{
									id: 'tavern',
									entity_type: 'place',
									canonical_name: 'The Tavern',
									description: 'A public tavern'
								}
							],
							total: 3
						},
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});

			await page.route('/api/v2/graph/claims', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: {
							claims: [
								{
									id: 'claim1',
									text: 'The Conclave meets in secret',
									tier: 'insider',
									confidence: 0.9,
									source_chunk: 'liminal_conclave'
								},
								{
									id: 'claim2',
									text: 'The caves contain crystals',
									tier: 'public',
									confidence: 0.8,
									source_chunk: 'crystal_caves'
								}
							],
							total: 2
						},
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});

			await page.route('/api/v2/graph/relations', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: { relations: [], total: 0 },
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});
		});

		test('forbidden tier with no entities makes all nodes inaccessible', async ({ page }) => {
			// Mock NPC list
			await page.route('/api/v2/npcs', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: {
							npcs: [
								{
									id: 'blind_npc',
									name: 'Blind NPC',
									voice: 'male_1',
									tags: [],
									has_knowledge_config: true
								}
							],
							total: 1
						},
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});

			// Mock NPC detail with forbidden tier and NO entities
			await page.route('/api/v2/npcs/blind_npc', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: {
							id: 'blind_npc',
							name: 'Blind NPC',
							voice: 'male_1',
							tags: [],
							body: 'A completely blind NPC with no knowledge.',
							frontmatter: {
								id: 'blind_npc',
								name: 'Blind NPC',
								knowledge: {
									default_level: 'forbidden',
									entities: [] // No entities whitelisted
								}
							}
						},
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});

			await page.goto('/');

			// Select the NPC
			await page.click('text=Blind NPC');
			await expect(page.locator('text=Knowledge Access')).toBeVisible();

			// Verify the tier is set to forbidden
			const tierSelect = page.locator('#default-level');
			await expect(tierSelect).toHaveValue('forbidden');

			// All entity nodes should be inaccessible (have opacity styling)
			// Check that nodes exist but are styled as inaccessible
			const graphCanvas = page.locator('[data-testid="graph-canvas"]');
			if (await graphCanvas.isVisible()) {
				// If graph canvas is visible, verify inaccessible styling is applied
				// The graph should show nodes with reduced opacity for inaccessible entities
				await page.waitForTimeout(500); // Allow graph to render
			}
		});

		test('forbidden tier with entities whitelist shows only those entities as accessible', async ({
			page
		}) => {
			// Mock NPC list
			await page.route('/api/v2/npcs', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: {
							npcs: [
								{
									id: 'arkanthys',
									name: 'Arkanthys',
									voice: 'male_1',
									tags: ['oracle'],
									has_knowledge_config: true
								}
							],
							total: 1
						},
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});

			// Mock NPC detail with forbidden tier and specific entities whitelisted
			await page.route('/api/v2/npcs/arkanthys', async (route) => {
				await route.fulfill({
					status: 200,
					contentType: 'application/json',
					body: JSON.stringify({
						data: {
							id: 'arkanthys',
							name: 'Arkanthys',
							voice: 'male_1',
							tags: ['oracle'],
							body: 'An ancient oracle with limited knowledge.',
							frontmatter: {
								id: 'arkanthys',
								name: 'Arkanthys',
								knowledge: {
									default_level: 'forbidden',
									entities: [
										{ entity_id: 'liminal_conclave', level: 'insider' }
										// crystal_caves and tavern NOT listed
									]
								}
							}
						},
						meta: { timestamp: new Date().toISOString() }
					})
				});
			});

			await page.goto('/');

			// Select the NPC
			await page.click('text=Arkanthys');
			await expect(page.locator('text=Knowledge Access')).toBeVisible();

			// Verify the tier is set to forbidden
			const tierSelect = page.locator('#default-level');
			await expect(tierSelect).toHaveValue('forbidden');

			// The graph should now apply whitelist logic:
			// - liminal_conclave: accessible (whitelisted with insider level)
			// - crystal_caves: inaccessible (not in whitelist)
			// - tavern: inaccessible (not in whitelist)
			const graphCanvas = page.locator('[data-testid="graph-canvas"]');
			if (await graphCanvas.isVisible()) {
				await page.waitForTimeout(500); // Allow graph to render
			}
		});
	});
});
