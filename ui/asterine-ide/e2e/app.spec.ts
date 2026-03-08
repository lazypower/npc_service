import { test, expect } from '@playwright/test';

test.describe('Asterine IDE', () => {
	test('loads the main page', async ({ page }) => {
		await page.goto('/');

		// Check header is present
		await expect(page.locator('header h1')).toContainText('Asterine Graph Explorer');
	});

	test('displays three-pane layout', async ({ page }) => {
		await page.goto('/');

		// Left pane - NPC list header
		await expect(page.getByRole('heading', { name: 'NPCs' })).toBeVisible();

		// Center pane - Graph canvas controls
		await expect(page.locator('label:has-text("Entities")')).toBeVisible();
		await expect(page.locator('label:has-text("Claims")')).toBeVisible();

		// Right pane - Chat panel
		await expect(page.locator('text=No active session')).toBeVisible();
	});

	test('shows NPC search input', async ({ page }) => {
		await page.goto('/');

		const searchInput = page.locator('input[placeholder="Search..."]');
		await expect(searchInput).toBeVisible();
	});

	test('displays new NPC button', async ({ page }) => {
		await page.goto('/');

		await expect(page.locator('button:has-text("+ New NPC")')).toBeVisible();
	});

	test('graph controls are functional', async ({ page }) => {
		await page.goto('/');

		// Check filter checkboxes exist
		const entitiesCheckbox = page.locator('input[type="checkbox"]').first();
		await expect(entitiesCheckbox).toBeVisible();

		// Check Fit and Refresh buttons
		await expect(page.locator('button:has-text("Fit")')).toBeVisible();
		await expect(page.locator('button:has-text("Refresh")')).toBeVisible();
	});

	test('chat panel shows prompt to start session', async ({ page }) => {
		await page.goto('/');

		await expect(page.locator('text=Select an NPC and click "Chat" to start')).toBeVisible();
	});

	test('confidence slider exists', async ({ page }) => {
		await page.goto('/');

		const slider = page.locator('input[type="range"]');
		await expect(slider).toBeVisible();
	});
});
