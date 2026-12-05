import { expect, test } from '@playwright/test';

const REGTEST_URL = process.env.REGTEST_BASE_URL ?? '';

const WALLET_A_MNEMONIC =
	'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';
const WALLET_B_MNEMONIC =
	'legal winner thank year wave sausage worth useful legal winner thank yellow';

function parseBtcTextToSats(text: string): bigint {
	const cleaned = text.replace(/\s*BTC\s*$/i, '').trim();
	const [whole, frac = ''] = cleaned.split('.');
	return BigInt(whole) * 100_000_000n + BigInt(frac.padEnd(8, '0').slice(0, 8));
}

function formatSatsToBtcText(sats: bigint): string {
	const whole = sats / 100_000_000n;
	const frac = (sats % 100_000_000n).toString().padStart(8, '0');
	return `${whole}.${frac} BTC`;
}

test.describe('Live Regtest Two-Wallet Acceptance Flow', () => {
	test.skip(
		!REGTEST_URL,
		'Set REGTEST_BASE_URL=http://localhost:8080 to execute against Docker Regtest stack'
	);

	test('Create Wallet A & B -> Fund A -> Send A to B -> Mine -> Realtime WS update on B -> Restart persistence -> Restore B', async ({
		browser
	}) => {
		test.setTimeout(90_000);
		const ctxA = await browser.newContext({ baseURL: REGTEST_URL });
		const ctxB = await browser.newContext({ baseURL: REGTEST_URL });
		const pageA = await ctxA.newPage();
		const pageB = await ctxB.newPage();

		// 1. Setup Wallet B first and capture its Regtest receive address
		await pageB.goto('/onboarding/import');
		await pageB.getByLabel('Quick Paste Phrase (optional)').fill(WALLET_B_MNEMONIC);
		await pageB.getByRole('button', { name: 'Continue to Set Password' }).click();
		await pageB.getByLabel('Wallet Name').fill('Wallet B');
		await pageB.getByLabel('Password (min 8 chars)').fill('WalletBPass1!');
		await pageB.getByLabel('Confirm Password').fill('WalletBPass1!');
		await pageB.getByRole('button', { name: /Encrypt & Finish Setup/i }).click();
		await expect(pageB).toHaveURL(/\/onboarding\/ready/);
		const addrB = (await pageB.locator('.font-mono.break-all').first().innerText()).trim();
		expect(addrB.startsWith('bcrt1q')).toBe(true);
		await pageB.getByRole('button', { name: /Open Wallet Dashboard/i }).click();
		await expect(pageB).toHaveURL(/\/dashboard/);
		await expect(pageB.getByText(/Equivalent .* sats/)).toBeVisible({ timeout: 15_000 });
		const beforeAvailB = parseBtcTextToSats(
			await pageB.getByTestId('available-balance-btc').innerText()
		);
		const beforePendingB = parseBtcTextToSats(
			await pageB.getByTestId('pending-balance-btc').innerText()
		);

		// 2. Setup Wallet A and fund via Regtest faucet
		await pageA.goto('/onboarding/import');
		await pageA.getByLabel('Quick Paste Phrase (optional)').fill(WALLET_A_MNEMONIC);
		await pageA.getByRole('button', { name: 'Continue to Set Password' }).click();
		await pageA.getByLabel('Wallet Name').fill('Wallet A');
		await pageA.getByLabel('Password (min 8 chars)').fill('WalletAPass1!');
		await pageA.getByLabel('Confirm Password').fill('WalletAPass1!');
		await pageA.getByRole('button', { name: /Encrypt & Finish Setup/i }).click();
		await pageA.getByRole('button', { name: /Open Wallet Dashboard/i }).click();
		await expect(pageA).toHaveURL(/\/dashboard/);
		await expect(pageA.getByText(/Equivalent .* sats/)).toBeVisible({ timeout: 15_000 });
		const beforeAvailA = parseBtcTextToSats(
			await pageA.getByTestId('available-balance-btc').innerText()
		);

		await pageA.getByRole('button', { name: /Fund 0\.25 BTC/i }).click();
		await expect(pageA.getByTestId('available-balance-btc')).toHaveText(
			formatSatsToBtcText(beforeAvailA + 25_000_000n),
			{
				timeout: 25_000
			}
		);

		// Verify page reload preserves unlocked session cleanly on Docker and allows local PSBT signing after reload
		await pageA.reload();
		await expect(pageA).toHaveURL(/\/dashboard/);
		await expect(pageA.getByTestId('available-balance-btc')).toHaveText(
			formatSatsToBtcText(beforeAvailA + 25_000_000n),
			{
				timeout: 15_000
			}
		);

		// 3. Send 0.10 BTC from Wallet A -> Wallet B
		await pageA.getByRole('link', { name: 'Send' }).first().click();
		await pageA.getByPlaceholder(/Enter regtest address/i).fill(addrB);
		await pageA.getByRole('button', { name: /Continue to Amount/i }).click();
		await pageA.getByPlaceholder('0.00100000').fill('0.10');
		await pageA.getByRole('button', { name: /Continue to Fee/i }).click();
		await pageA.getByRole('button', { name: /Review PSBT Transaction/i }).click();
		await pageA.getByPlaceholder('Enter vault password').fill('WalletAPass1!');
		await pageA.getByRole('button', { name: /Approve, Sign & Broadcast/i }).click();
		await expect(pageA.getByText(/Transaction Broadcast/i)).toBeVisible({ timeout: 15_000 });

		// 4. Verify Wallet B receives automatic realtime pending update on Dashboard, then mine 1 block to confirm
		await expect(pageB.getByTestId('pending-balance-btc')).toHaveText(
			formatSatsToBtcText(beforePendingB + 10_000_000n),
			{
				timeout: 20_000
			}
		);
		await pageA.getByRole('link', { name: 'Dashboard' }).first().click();
		await pageA.getByRole('button', { name: /Mine 1 Block/i }).click();
		await expect(pageB.getByTestId('available-balance-btc')).toHaveText(
			formatSatsToBtcText(beforeAvailB + 10_000_000n),
			{
				timeout: 20_000
			}
		);
		await expect(pageB.getByText(/Confirming|Confirmed/i).first()).toBeVisible({
			timeout: 20_000
		});

		// 5. Restore Wallet B in a fresh isolated browser context and verify funds persist
		const ctxRestore = await browser.newContext({ baseURL: REGTEST_URL });
		const pageRestore = await ctxRestore.newPage();
		await pageRestore.goto('/onboarding/import');
		await pageRestore.getByLabel('Quick Paste Phrase (optional)').fill(WALLET_B_MNEMONIC);
		await pageRestore.getByRole('button', { name: 'Continue to Set Password' }).click();
		await pageRestore.getByLabel('Wallet Name').fill('Wallet B Restored');
		await pageRestore.getByLabel('Password (min 8 chars)').fill('WalletBPass1!');
		await pageRestore.getByLabel('Confirm Password').fill('WalletBPass1!');
		await pageRestore.getByRole('button', { name: /Encrypt & Finish Setup/i }).click();
		await pageRestore.getByRole('button', { name: /Open Wallet Dashboard/i }).click();
		await expect(pageRestore.getByTestId('available-balance-btc')).toHaveText(
			formatSatsToBtcText(beforeAvailB + 10_000_000n),
			{
				timeout: 20_000
			}
		);

		await ctxA.close();
		await ctxB.close();
		await ctxRestore.close();
	});

	test('Create New Wallet -> Backup -> Verify Challenge Words -> Password -> Dashboard on Docker stack', async ({
		browser
	}) => {
		const ctx = await browser.newContext({ baseURL: REGTEST_URL });
		const page = await ctx.newPage();
		const pageErrors: string[] = [];
		const serverErrors: number[] = [];
		page.on('pageerror', (err) => pageErrors.push(err.message));
		page.on('response', (res) => {
			if (res.status() >= 500) serverErrors.push(res.status());
		});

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
			const match = /Word #(\d+)/.exec((await label.innerText()).trim());
			expect(match).not.toBeNull();
			const wordNumber = Number(match![1]);
			const forId = await label.getAttribute('for');
			expect(forId).toBeTruthy();
			await page.locator(`#${forId}`).fill(words[wordNumber - 1]);
		}

		await page.getByRole('button', { name: /Continue to Password/i }).click();
		await expect(page).toHaveURL(/\/onboarding\/password/);

		await page.getByLabel('Wallet Name').fill('Live Created Wallet');
		await page.getByLabel('Password (min 8 chars)').fill('LiveCreatePass2026!');
		await page.getByLabel('Confirm Password').fill('LiveCreatePass2026!');
		await page.getByRole('button', { name: /Encrypt & Finish Setup/i }).click();

		await expect(page).toHaveURL(/\/onboarding\/ready/);
		await expect(page.getByText(/bcrt1q/)).toBeVisible();
		await page.getByRole('button', { name: /Open Wallet Dashboard/i }).click();
		await expect(page).toHaveURL(/\/dashboard/);

		expect(pageErrors).toEqual([]);
		expect(serverErrors).toEqual([]);
		await ctx.close();
	});
});
