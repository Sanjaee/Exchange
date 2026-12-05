import { expect, test } from '@playwright/test';

const TEST_MNEMONIC_A =
	'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';

test.describe('Non-custodial onboarding, security & BTC-only invariants', () => {
	test('creates new mnemonic wallet, verifies challenge words without errors, and encrypts local vault', async ({
		page
	}) => {
		const pageErrors: string[] = [];
		page.on('pageerror', (err) => pageErrors.push(err.message));

		await page.goto('/onboarding');
		await page.getByRole('button', { name: /Create a New Wallet/i }).click();
		await expect(page).toHaveURL(/\/onboarding\/create/);

		await page.getByRole('button', { name: /Generate Recovery Phrase/i }).click();
		await expect(page).toHaveURL(/\/onboarding\/backup/);

		await page.getByRole('button', { name: /Reveal Recovery Phrase/i }).click();
		const words: string[] = [];
		for (let i = 0; i < 12; i++) {
			words.push((await page.getByTestId(`mnemonic-word-${i}`).innerText()).trim());
		}
		expect(words).toHaveLength(12);

		await page.getByRole('checkbox').check();
		await page.getByRole('button', { name: /Verify Recovery Phrase/i }).click();
		await expect(page).toHaveURL(/\/onboarding\/verify/);
		await expect(page.getByText('Internal Error')).toHaveCount(0);

		const labels = await page.locator('label[for^="word-"]').all();
		expect(labels).toHaveLength(3);
		for (const label of labels) {
			const labelText = (await label.innerText()).trim();
			const match = /Word #(\d+)/.exec(labelText);
			expect(match).not.toBeNull();
			const wordNumber = Number(match![1]);
			const forId = await label.getAttribute('for');
			expect(forId).toBeTruthy();
			await page.locator(`#${forId}`).fill(words[wordNumber - 1]);
		}

		await page.getByRole('button', { name: /Continue to Password/i }).click();
		await expect(page).toHaveURL(/\/onboarding\/password/);

		await page.getByLabel('Wallet Name').fill('Created Wallet');
		await page.getByLabel('Password (min 8 chars)').fill('CreatePass2026!');
		await page.getByLabel('Confirm Password').fill('CreatePass2026!');
		await page.getByRole('button', { name: /Encrypt & Finish Setup/i }).click();

		await expect(page).toHaveURL(/\/onboarding\/ready/);
		await expect(page.getByText(/bcrt1q/)).toBeVisible();
		await page.getByRole('button', { name: /Open Wallet Dashboard/i }).click();
		await expect(page).toHaveURL(/\/dashboard/);
		expect(pageErrors).toEqual([]);
	});

	test('imports mnemonic, encrypts vault, blocks plaintext seed storage & network leaks, locks/unlocks, and enforces cross-network validation', async ({
		page
	}) => {
		const outboundBodies: string[] = [];
		page.on('request', (req) => {
			if (req.url().includes('/api/')) {
				outboundBodies.push(req.postData() ?? '');
			}
		});

		await page.goto('/onboarding/import');
		await page.getByLabel('Quick Paste Phrase (optional)').fill(TEST_MNEMONIC_A);
		await expect(page.getByText('Valid 12-word BIP39 recovery phrase.')).toBeVisible();
		await page.getByRole('button', { name: 'Continue to Set Password' }).click();

		await page.getByLabel('Wallet Name').fill('Playwright Wallet A');
		await page.getByLabel('Password (min 8 chars)').fill('StrongPass2026!');
		await page.getByLabel('Confirm Password').fill('StrongPass2026!');
		await page.getByRole('button', { name: /Encrypt & Finish Setup/i }).click();

		await expect(page).toHaveURL(/\/onboarding\/ready/);
		await expect(page.getByText(/bcrt1q/)).toBeVisible();
		await page.getByRole('button', { name: /Open Wallet Dashboard/i }).click();

		await expect(page).toHaveURL(/\/dashboard/);
		// BTC & sats only, zero fiat
		await expect(page.getByText('0.00000000 BTC').first()).toBeVisible();
		await expect(page.getByText('Equivalent 0 sats')).toBeVisible();
		await expect(page.getByText(/USD|IDR/)).toHaveCount(0);

		// Verify mnemonic never appears in localStorage or sessionStorage or outbound requests
		const storageDump = await page.evaluate(() =>
			JSON.stringify({ local: window.localStorage, session: window.sessionStorage })
		);
		expect(storageDump).not.toContain('abandon');
		for (const body of outboundBodies) {
			expect(body).not.toContain('abandon');
			expect(body).not.toContain('tprv');
			expect(body).not.toContain('xprv');
		}

		// Hard reload keeps watch-only session unlocked within auto-lock window (Phantom-style) without leaking secrets
		await page.reload();
		await expect(page).toHaveURL(/\/dashboard/);
		const reloadStorageDump = await page.evaluate(() =>
			JSON.stringify({ local: window.localStorage, session: window.sessionStorage })
		);
		expect(reloadStorageDump).not.toContain('abandon');
		expect(reloadStorageDump).not.toContain('tprv');
		expect(reloadStorageDump).not.toContain('xprv');

		// Manual Lock & Unlock flow stays locked even across reload
		await page.getByRole('button', { name: 'Lock', exact: true }).click();
		await expect(page).toHaveURL(/\/unlock/);
		await page.reload();
		await expect(page).toHaveURL(/\/unlock/);
		await page.getByPlaceholder('Enter local vault password').fill('StrongPass2026!');
		await page.getByRole('button', { name: /Unlock Wallet/i }).click();
		await expect(page).toHaveURL(/\/dashboard/);

		// Expired idle timeout automatically locks back to /unlock
		await page.evaluate(() => {
			const raw = window.sessionStorage.getItem('btc_wallet_watch_session_v1');
			if (raw) {
				const parsed = JSON.parse(raw) as { expiresAt?: number | null; lastActivityAt?: number };
				parsed.expiresAt = Date.now() - 1000;
				parsed.lastActivityAt = Date.now() - 400_000;
				window.sessionStorage.setItem('btc_wallet_watch_session_v1', JSON.stringify(parsed));
			}
		});
		await page.reload();
		await expect(page).toHaveURL(/\/unlock/);
		await page.getByPlaceholder('Enter local vault password').fill('StrongPass2026!');
		await page.getByRole('button', { name: /Unlock Wallet/i }).click();
		await expect(page).toHaveURL(/\/dashboard/);

		// In-app Receive QR & BIP84 address check
		await page.getByRole('link', { name: 'Receive' }).first().click();
		await expect(page).toHaveURL(/\/receive/);
		await expect(page.getByAltText('Bitcoin receive QR code')).toBeVisible();
		await expect(page.getByText('bcrt1q6rz28mcfaxtmd6v789l9rrlrusdprr9pz3cppk')).toBeVisible();

		// Cross-network rejection on Send screen (Mainnet bc1q address rejected while on Regtest)
		await page.getByRole('link', { name: 'Send' }).first().click();
		await expect(page).toHaveURL(/\/send/);
		await page
			.getByPlaceholder(/Enter regtest address/i)
			.fill('bc1qcr8te4kr609gcawutmrza0j4xv80jy8z306fyu');
		await expect(page.getByText(/Cross-network address rejected/i)).toBeVisible();

		// Network switch isolation & Mainnet confirmation gate
		await page.getByRole('link', { name: 'Settings' }).first().click();
		await expect(page).toHaveURL(/\/settings/);
		await page.getByRole('link', { name: /Network/i }).click();
		await expect(page).toHaveURL(/\/settings\/network/);

		await page.getByRole('button', { name: /Signet/i }).click();
		await page.getByRole('link', { name: 'Receive' }).first().click();
		await expect(page.getByText(/^tb1q/).first()).toBeVisible();

		await page.getByRole('link', { name: 'Settings' }).first().click();
		await page.getByRole('link', { name: /Network/i }).click();
		await page.getByRole('button', { name: /Mainnet/i }).click();
		await expect(page.getByText('Activate Bitcoin Mainnet')).toBeVisible();
		await page.getByPlaceholder('Type MAINNET').fill('MAINNET');
		await page.getByRole('button', { name: 'Switch to Mainnet' }).click();

		await page.getByRole('link', { name: 'Receive' }).first().click();
		await expect(page.getByText('bc1qcr8te4kr609gcawutmrza0j4xv80jy8z306fyu')).toBeVisible();
	});
});
