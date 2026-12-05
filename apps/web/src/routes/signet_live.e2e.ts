import { expect, test } from '@playwright/test';

const SIGNET_URL = process.env.SIGNET_BASE_URL ?? '';

test.describe('Live Signet Docker Auto-Detect & Onboarding Smoke', () => {
	test.skip(
		!SIGNET_URL,
		'Set SIGNET_BASE_URL=http://localhost:8082 to execute against Docker Signet stack'
	);

	test('auto-detects Signet network on onboarding, generates tb1q address, and opens Dashboard cleanly', async ({
		browser
	}) => {
		const ctx = await browser.newContext({ baseURL: SIGNET_URL });
		const page = await ctx.newPage();
		const pageErrors: string[] = [];
		const serverErrors: number[] = [];
		page.on('pageerror', (err) => pageErrors.push(err.message));
		page.on('response', (res) => {
			if (res.status() >= 500) serverErrors.push(res.status());
		});

		await page.goto('/onboarding');
		await expect(page.getByText('Signet').first()).toBeVisible();

		await page.getByRole('button', { name: /Create a New Wallet/i }).click();
		await expect(page).toHaveURL(/\/onboarding\/create/);
		await page.getByRole('button', { name: /Generate Recovery Phrase/i }).click();
		await expect(page).toHaveURL(/\/onboarding\/backup/);

		await page.getByRole('button', { name: /Reveal Recovery Phrase/i }).click();
		const words: string[] = [];
		for (let i = 0; i < 12; i++) {
			words.push((await page.getByTestId(`mnemonic-word-${i}`).innerText()).trim());
		}
		await page.getByRole('checkbox').check();
		await page.getByRole('button', { name: /Verify Recovery Phrase/i }).click();
		await expect(page).toHaveURL(/\/onboarding\/verify/);

		const labels = await page.locator('label[for^="word-"]').all();
		for (const label of labels) {
			const match = /Word #(\d+)/.exec((await label.innerText()).trim());
			expect(match).not.toBeNull();
			const wordNumber = Number(match![1]);
			const forId = await label.getAttribute('for');
			expect(forId).toBeTruthy();
			await page.locator(`#${forId}`).fill(words[wordNumber - 1]);
		}
		await page.getByRole('button', { name: /Continue to Password/i }).click();

		await page.getByLabel('Wallet Name').fill('Signet Smoke Wallet');
		await page.getByLabel('Password (min 8 chars)').fill('SignetPass2026!');
		await page.getByLabel('Confirm Password').fill('SignetPass2026!');
		await page.getByRole('button', { name: /Encrypt & Finish Setup/i }).click();

		await expect(page).toHaveURL(/\/onboarding\/ready/);
		await expect(page.getByText(/^tb1q/).first()).toBeVisible();
		await page.getByRole('button', { name: /Open Wallet Dashboard/i }).click();
		await expect(page).toHaveURL(/\/dashboard/);
		await expect(page.getByText('Signet').first()).toBeVisible();

		expect(pageErrors).toEqual([]);
		expect(serverErrors).toEqual([]);
		await ctx.close();
	});
});
