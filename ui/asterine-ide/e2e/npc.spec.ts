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
});
