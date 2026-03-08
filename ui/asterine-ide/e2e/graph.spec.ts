import { test, expect } from '@playwright/test';

test.describe('Graph Canvas', () => {
	test.beforeEach(async ({ page }) => {
		// Mock all graph endpoints
		await page.route('/api/v1/graph/entities', async (route) => {
			await route.fulfill({
				status: 200,
				contentType: 'application/json',
				body: JSON.stringify({
					data: {
						entities: [
							{
								id: 'e001',
								type: 'entity',
								entity_type: 'group',
								canonical_name: 'Ornata',
								description: 'A lineage with gold lattice bones.'
							},
							{
								id: 'e002',
								type: 'entity',
								entity_type: 'place',
								canonical_name: 'Crystal Caves',
								description: 'Underground caverns.'
							}
						],
						total: 2
					}
				})
			});
		});

		await page.route('/api/v1/graph/claims', async (route) => {
			await route.fulfill({
				status: 200,
				contentType: 'application/json',
				body: JSON.stringify({
					data: {
						claims: [
							{
								id: 'c001',
								type: 'claim',
								text: 'The Ornata possess gold lattice bones.',
								confidence: 0.95,
								source_chunk: 'entity:ornata'
							}
						],
						total: 1
					}
				})
			});
		});

		await page.route('/api/v1/graph/relations', async (route) => {
			await route.fulfill({
				status: 200,
				contentType: 'application/json',
				body: JSON.stringify({
					data: {
						relations: [
							{
								id: 'r001',
								source: 'e001',
								target: 'e002',
								type: 'located_in',
								confidence: 1.0
							}
						],
						total: 1
					}
				})
			});
		});

		// Mock NPC list (needed for the page to load properly)
		await page.route('/api/v2/npcs', async (route) => {
			await route.fulfill({
				status: 200,
				contentType: 'application/json',
				body: JSON.stringify({
					data: { npcs: [], total: 0 }
				})
			});
		});
	});

	test('renders graph canvas container', async ({ page }) => {
		await page.goto('/');

		// The cytoscape container should be present
		// It's a div that cytoscape renders into
		const graphContainer = page.locator('.h-full.w-full').first();
		await expect(graphContainer).toBeVisible();
	});

	test('shows graph filter controls', async ({ page }) => {
		await page.goto('/');

		// Check all filter checkboxes
		await expect(page.locator('label:has-text("Entities")')).toBeVisible();
		await expect(page.locator('label:has-text("Claims")')).toBeVisible();
		await expect(page.locator('label:has-text("NPCs")')).toBeVisible();
	});

	test('can toggle entity visibility', async ({ page }) => {
		await page.goto('/');

		// Find the entities checkbox (first one)
		const entitiesLabel = page.locator('label:has-text("Entities")');
		const checkbox = entitiesLabel.locator('input[type="checkbox"]');

		// Should be checked by default
		await expect(checkbox).toBeChecked();

		// Click to uncheck
		await checkbox.click();
		await expect(checkbox).not.toBeChecked();

		// Click to check again
		await checkbox.click();
		await expect(checkbox).toBeChecked();
	});

	test('confidence slider adjusts threshold', async ({ page }) => {
		await page.goto('/');

		const slider = page.locator('input[type="range"]');
		await expect(slider).toHaveAttribute('min', '0');
		await expect(slider).toHaveAttribute('max', '1');

		// Check initial value display
		await expect(page.locator('text=0.0')).toBeVisible();

		// Adjust slider
		await slider.fill('0.5');
		await expect(page.locator('text=0.5')).toBeVisible();
	});

	test('fit button is clickable', async ({ page }) => {
		await page.goto('/');

		const fitButton = page.locator('button:has-text("Fit")');
		await expect(fitButton).toBeEnabled();
		await fitButton.click();
		// Button should still be there after click
		await expect(fitButton).toBeVisible();
	});

	test('refresh button reloads graph data', async ({ page }) => {
		let requestCount = 0;
		await page.route('/api/v1/graph/entities', async (route) => {
			requestCount++;
			await route.fulfill({
				status: 200,
				contentType: 'application/json',
				body: JSON.stringify({
					data: { entities: [], total: 0 }
				})
			});
		});

		await page.goto('/');

		// Wait for initial load
		await page.waitForTimeout(500);
		const initialCount = requestCount;

		// Click refresh
		await page.click('button:has-text("Refresh")');

		// Wait for request
		await page.waitForTimeout(500);

		// Should have made another request
		expect(requestCount).toBeGreaterThan(initialCount);
	});
});
