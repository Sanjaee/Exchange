<script lang="ts">
	import { resolve } from '$app/paths';
	import jsQR from 'jsqr';
	import {
		ArrowLeft,
		ArrowRight,
		CheckCircle2,
		ClipboardPaste,
		QrCode,
		SlidersHorizontal,
		ShieldCheck,
		Upload,
		Camera
	} from '@lucide/svelte';
	import { apiClient, ApiUnavailableError } from '#lib/api/client.ts';
	import { parseBitcoinQrPayload, validateBitcoinAddress } from '#lib/bitcoin/address.ts';
	import { getExplorerTxUrl } from '#lib/bitcoin/networks.ts';
	import {
		DUST_THRESHOLD_SATS,
		buildUnsignedPsbt,
		outpointKey,
		selectCoins,
		type BuiltPsbtResult,
		type SpendableUtxo
	} from '#lib/bitcoin/psbt.ts';
	import {
		createFeeEstimateQuery,
		createSnapshotQuery,
		invalidateWalletQueries
	} from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import {
		formatBtc,
		formatSats,
		parseBtcToSats,
		parseSatsInput,
		truncateMiddle
	} from '#lib/utils.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Input from '#lib/components/ui/Input.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';

	type WizardStep = 'recipient' | 'amount' | 'fee' | 'review' | 'success';

	const snapshotQuery = createSnapshotQuery();
	const feeQuery = createFeeEstimateQuery();

	let step = $state<WizardStep>('recipient');
	let recipientInput = $state('');
	let amountUnit = $state<'btc' | 'sats'>('btc');
	let amountInput = $state('');
	let isMaxSweep = $state(false);
	let feeTier = $state<'slow' | 'normal' | 'fast' | 'custom'>('normal');
	let customFeeRate = $state('2');
	let selectedOutpoints = $state<string[]>([]);
	let utxoDialogOpen = $state(false);
	let qrDialogOpen = $state(false);
	let qrStatus = $state<string | null>(null);
	let videoEl = $state<HTMLVideoElement | null>(null);
	let cameraStream: MediaStream | null = null;
	let cameraLoopTimer: number | null = null;

	let reviewPsbt = $state<BuiltPsbtResult | null>(null);
	let passwordInput = $state('');
	let sending = $state(false);
	let stepError = $state<string | null>(null);
	let broadcastTxid = $state<string | null>(null);
	let broadcastRawHex = $state<string | null>(null);
	let offlineSignedOnly = $state(false);

	const spendableUtxos = $derived.by<SpendableUtxo[]>(() => {
		const raw = snapshotQuery.data?.utxos ?? [];
		return raw.map((u) => ({
			txid: u.txid,
			vout: u.vout,
			valueSats: BigInt(u.value_sats),
			address: u.address,
			chain: u.chain,
			derivationIndex: u.derivation_index,
			scriptPubKeyHex: u.script_pubkey_hex,
			isConfirmed: u.is_confirmed,
			isLocked: u.is_locked,
			isSpent: u.is_spent
		}));
	});

	const availableSats = $derived(BigInt(snapshotQuery.data?.balance.available_sats ?? 0));
	const addrValidation = $derived(
		recipientInput.trim() ? validateBitcoinAddress(recipientInput, walletStore.activeNetwork) : null
	);

	const activeFeeRate = $derived.by(() => {
		const fees = feeQuery.data;
		if (feeTier === 'slow') return fees?.slow_sat_vb ?? 1;
		if (feeTier === 'normal') return fees?.normal_sat_vb ?? 2;
		if (feeTier === 'fast') return fees?.fast_sat_vb ?? 5;
		const parsed = Number(customFeeRate);
		return Number.isFinite(parsed) && parsed >= 1 ? Math.ceil(parsed) : 1;
	});

	const parsedAmountSats = $derived.by<bigint | null>(() => {
		if (isMaxSweep) return availableSats;
		if (!amountInput.trim()) return null;
		try {
			return amountUnit === 'btc' ? parseBtcToSats(amountInput) : parseSatsInput(amountInput);
		} catch {
			return null;
		}
	});

	function stopCameraScanner() {
		if (cameraLoopTimer !== null) {
			window.cancelAnimationFrame(cameraLoopTimer);
			cameraLoopTimer = null;
		}
		if (cameraStream) {
			for (const track of cameraStream.getTracks()) {
				track.stop();
			}
			cameraStream = null;
		}
	}

	$effect(() => {
		if (!qrDialogOpen) {
			stopCameraScanner();
		}
	});

	async function pasteAddress() {
		stepError = null;
		const txt = await navigator.clipboard.readText();
		applyScannedQrText(txt);
	}

	function applyScannedQrText(raw: string) {
		const parsed = parseBitcoinQrPayload(raw);
		recipientInput = parsed.address;
		if (parsed.amountBtc) {
			amountUnit = 'btc';
			amountInput = parsed.amountBtc;
			isMaxSweep = false;
		}
	}

	async function startCameraQrScan() {
		qrStatus = null;
		if (!navigator.mediaDevices?.getUserMedia) {
			qrStatus = 'Camera API unavailable in this browser. Upload a QR image instead.';
			return;
		}
		try {
			cameraStream = await navigator.mediaDevices.getUserMedia({
				video: { facingMode: 'environment' }
			});
			if (videoEl) {
				videoEl.srcObject = cameraStream;
				await videoEl.play();
			}
			const canvas = document.createElement('canvas');
			const ctx = canvas.getContext('2d');
			const tick = () => {
				if (!videoEl || !ctx || videoEl.readyState < 2) {
					cameraLoopTimer = window.requestAnimationFrame(tick);
					return;
				}
				canvas.width = videoEl.videoWidth;
				canvas.height = videoEl.videoHeight;
				ctx.drawImage(videoEl, 0, 0, canvas.width, canvas.height);
				const imgData = ctx.getImageData(0, 0, canvas.width, canvas.height);
				const decoded = jsQR(imgData.data, imgData.width, imgData.height);
				if (decoded?.data) {
					applyScannedQrText(decoded.data);
					qrDialogOpen = false;
					stopCameraScanner();
					return;
				}
				cameraLoopTimer = window.requestAnimationFrame(tick);
			};
			cameraLoopTimer = window.requestAnimationFrame(tick);
		} catch {
			qrStatus = 'Camera permission denied or unavailable. Upload a QR image file below.';
		}
	}

	async function handleQrImageUpload(e: Event) {
		qrStatus = null;
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		if (!file) return;

		const bitmap = await createImageBitmap(file);
		const canvas = document.createElement('canvas');
		canvas.width = bitmap.width;
		canvas.height = bitmap.height;
		const ctx = canvas.getContext('2d');
		if (!ctx) return;
		ctx.drawImage(bitmap, 0, 0);
		const imgData = ctx.getImageData(0, 0, canvas.width, canvas.height);
		const decoded = jsQR(imgData.data, imgData.width, imgData.height);
		if (!decoded?.data) {
			qrStatus = 'No valid Bitcoin QR code found in image.';
			return;
		}
		applyScannedQrText(decoded.data);
		qrDialogOpen = false;
	}

	function proceedFromRecipient() {
		stepError = null;
		const check = validateBitcoinAddress(recipientInput, walletStore.activeNetwork);
		if (!check.valid) {
			stepError = check.error ?? 'Invalid recipient address.';
			return;
		}
		recipientInput = check.address;
		step = 'amount';
	}

	function proceedFromAmount() {
		stepError = null;
		if (!isMaxSweep) {
			if (parsedAmountSats === null) {
				stepError = 'Enter a valid Bitcoin or satoshi amount.';
				return;
			}
			if (parsedAmountSats < DUST_THRESHOLD_SATS) {
				stepError = `Amount must be at least ${DUST_THRESHOLD_SATS} sats (dust limit).`;
				return;
			}
		} else if (availableSats < DUST_THRESHOLD_SATS) {
			stepError = 'Available spendable balance is below dust threshold.';
			return;
		}
		step = 'fee';
	}

	function toggleOutpoint(key: string) {
		if (selectedOutpoints.includes(key)) {
			selectedOutpoints = selectedOutpoints.filter((k) => k !== key);
		} else {
			selectedOutpoints = [...selectedOutpoints, key];
		}
	}

	function buildReview() {
		stepError = null;
		const changeIdx = 0;
		const changeInfo = walletStore.deriveLocalAddress('internal', changeIdx);
		if (!changeInfo) {
			stepError = 'Wallet must be unlocked to derive local change address.';
			return;
		}

		try {
			const plan = selectCoins({
				utxos: spendableUtxos,
				recipientAddress: recipientInput,
				amountSats: parsedAmountSats ?? 0n,
				feeRateSatVb: activeFeeRate,
				changeAddress: changeInfo.address,
				changeIndex: changeIdx,
				network: walletStore.activeNetwork,
				isMaxSweep,
				selectedOutpoints
			});
			reviewPsbt = buildUnsignedPsbt(plan);
			step = 'review';
		} catch (err) {
			stepError = err instanceof Error ? err.message : 'Unable to construct PSBT.';
		}
	}

	async function handleSignAndBroadcast(e: SubmitEvent) {
		e.preventDefault();
		if (!reviewPsbt || !walletStore.activeWalletId) return;
		stepError = null;
		sending = true;
		offlineSignedOnly = false;

		try {
			// Re-authenticate with vault password, derive ephemeral signing key, and immediately wipe seed bytes.
			const signed = await walletStore.signPsbtWithPassword(passwordInput, {
				psbtBytes: reviewPsbt.psbtBytes,
				inputRefs: reviewPsbt.plan.selectedUtxos.map((u) => ({
					chain: u.chain,
					derivationIndex: u.derivationIndex
				})),
				expectedRecipient: {
					address: reviewPsbt.plan.recipientAddress,
					amountSats: reviewPsbt.plan.sendAmountSats
				},
				expectedChange: reviewPsbt.plan.changeAddress
					? {
							address: reviewPsbt.plan.changeAddress,
							index: reviewPsbt.plan.changeIndex ?? 0,
							amountSats: reviewPsbt.plan.changeAmountSats
						}
					: null,
				maxFeeSats: reviewPsbt.plan.feeSats * 2n + 5000n
			});

			passwordInput = '';
			broadcastRawHex = signed.signedTxHex;

			try {
				const res = await apiClient.broadcastTransaction({
					wallet_id: walletStore.activeWalletId,
					network: walletStore.activeNetwork,
					raw_tx_hex: signed.signedTxHex
				});
				broadcastTxid = res.txid;
				invalidateWalletQueries(walletStore.activeWalletId, walletStore.activeNetwork);
				step = 'success';
			} catch (err) {
				if (err instanceof ApiUnavailableError) {
					broadcastTxid = signed.txid;
					offlineSignedOnly = true;
					step = 'success';
				} else {
					throw err;
				}
			}
		} catch (err) {
			stepError = err instanceof Error ? err.message : 'Signing or broadcast failed.';
		} finally {
			sending = false;
		}
	}

	function resetWizard() {
		step = 'recipient';
		recipientInput = '';
		amountInput = '';
		isMaxSweep = false;
		selectedOutpoints = [];
		reviewPsbt = null;
		passwordInput = '';
		stepError = null;
		broadcastTxid = null;
		broadcastRawHex = null;
		offlineSignedOnly = false;
	}
</script>

<AppShell nodeConnected={snapshotQuery.data?.network_status.node_connected ?? null}>
	<div class="mx-auto max-w-2xl space-y-6">
		<div class="flex items-center justify-between">
			<div>
				<h1 class="text-2xl font-bold text-white">Send Bitcoin</h1>
				<p class="mt-1 text-xs text-slate-400">
					PSBT construction & local browser signing on <strong class="text-slate-200 uppercase">
						{walletStore.activeNetwork}
					</strong>
				</p>
			</div>
			<Badge variant={walletStore.activeNetwork}>{walletStore.activeNetwork}</Badge>
		</div>

		{#if step === 'recipient'}
			<Card class="space-y-4 p-6">
				<div class="text-sm font-semibold text-white">1. Recipient Address</div>

				<div class="space-y-2">
					<Input
						bind:value={recipientInput}
						placeholder={`Enter ${walletStore.activeNetwork} address (${walletStore.activeNetwork === 'mainnet' ? 'bc1q...' : walletStore.activeNetwork === 'signet' ? 'tb1q...' : 'bcrt1q...'})`}
						class="font-mono text-xs"
						autocomplete="off"
						spellcheck={false}
					/>

					<div class="flex flex-wrap gap-2">
						<Button variant="secondary" size="sm" onclick={() => void pasteAddress()}>
							<ClipboardPaste class="h-3.5 w-3.5" />
							Paste
						</Button>
						<Button variant="secondary" size="sm" onclick={() => (qrDialogOpen = true)}>
							<QrCode class="h-3.5 w-3.5" />
							Scan QR
						</Button>
					</div>
				</div>

				{#if addrValidation}
					{#if addrValidation.valid}
						<Alert variant="success" class="text-xs">
							Valid {walletStore.activeNetwork} address ({addrValidation.scriptType}).
						</Alert>
					{:else}
						<Alert variant="destructive" class="text-xs">{addrValidation.error}</Alert>
					{/if}
				{/if}

				{#if stepError}
					<Alert variant="destructive" class="text-xs">{stepError}</Alert>
				{/if}

				<Button size="lg" class="w-full" onclick={proceedFromRecipient}>
					Continue to Amount
					<ArrowRight class="h-4 w-4" />
				</Button>
			</Card>
		{:else if step === 'amount'}
			<Card class="space-y-5 p-6">
				<div class="flex items-center justify-between">
					<button
						type="button"
						onclick={() => (step = 'recipient')}
						class="inline-flex cursor-pointer items-center gap-1 text-xs text-slate-400 hover:text-white"
					>
						<ArrowLeft class="h-3.5 w-3.5" />
						Change Recipient
					</button>
					<span class="font-mono text-xs text-slate-400">
						Available: {formatBtc(availableSats)} BTC
					</span>
				</div>

				<div class="space-y-2">
					<div class="flex items-center justify-between">
						<span class="text-sm font-semibold text-white">2. Amount</span>
						<div class="flex items-center gap-1.5">
							<button
								type="button"
								onclick={() => {
									amountUnit = amountUnit === 'btc' ? 'sats' : 'btc';
									isMaxSweep = false;
									amountInput = '';
								}}
								class="cursor-pointer rounded-lg border border-white/10 bg-white/5 px-2.5 py-1 text-xs text-slate-300 hover:text-white"
							>
								Unit: {amountUnit.toUpperCase()}
							</button>
							<button
								type="button"
								onclick={() => {
									isMaxSweep = !isMaxSweep;
								}}
								class={`cursor-pointer rounded-lg border px-2.5 py-1 text-xs font-medium ${
									isMaxSweep
										? 'border-amber-400 bg-amber-500/20 text-amber-300'
										: 'border-white/10 bg-white/5 text-slate-300 hover:text-white'
								}`}
							>
								Max
							</button>
						</div>
					</div>

					{#if isMaxSweep}
						<div
							class="rounded-xl border border-amber-500/30 bg-amber-500/10 p-3.5 text-xs text-amber-200"
						>
							Sweeping all spendable unlocked UTXOs ({formatBtc(availableSats)} BTC minus network fee).
						</div>
					{:else}
						<Input
							bind:value={amountInput}
							placeholder={amountUnit === 'btc' ? '0.00100000' : '100000'}
							class="font-mono text-base"
							inputmode="decimal"
						/>
					{/if}

					{#if parsedAmountSats !== null && !isMaxSweep}
						<div class="font-mono text-xs text-slate-400">
							Equivalent {amountUnit === 'btc'
								? formatSats(parsedAmountSats)
								: `${formatBtc(parsedAmountSats)} BTC`}
						</div>
					{/if}
				</div>

				{#if stepError}
					<Alert variant="destructive" class="text-xs">{stepError}</Alert>
				{/if}

				<Button size="lg" class="w-full" onclick={proceedFromAmount}>
					Continue to Fee & UTXOs
					<ArrowRight class="h-4 w-4" />
				</Button>
			</Card>
		{:else if step === 'fee'}
			<Card class="space-y-5 p-6">
				<div class="flex items-center justify-between">
					<button
						type="button"
						onclick={() => (step = 'amount')}
						class="inline-flex cursor-pointer items-center gap-1 text-xs text-slate-400 hover:text-white"
					>
						<ArrowLeft class="h-3.5 w-3.5" />
						Back to Amount
					</button>
					<Button variant="outline" size="sm" onclick={() => (utxoDialogOpen = true)}>
						<SlidersHorizontal class="h-3.5 w-3.5" />
						Coin Control ({selectedOutpoints.length || 'Auto'})
					</Button>
				</div>

				<div class="space-y-2">
					<div class="text-sm font-semibold text-white">3. Network Fee Rate</div>
					<div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
						{#each [{ id: 'slow', label: 'Slow', rate: feeQuery.data?.slow_sat_vb ?? 1 }, { id: 'normal', label: 'Normal', rate: feeQuery.data?.normal_sat_vb ?? 2 }, { id: 'fast', label: 'Fast', rate: feeQuery.data?.fast_sat_vb ?? 5 }] as tier (tier.id)}
							<button
								type="button"
								onclick={() => (feeTier = tier.id as 'slow' | 'normal' | 'fast')}
								class={`cursor-pointer rounded-xl border p-3 text-left ${
									feeTier === tier.id
										? 'border-amber-400/70 bg-amber-500/10 text-white'
										: 'border-white/10 bg-[#0d1018] text-slate-300 hover:border-white/20'
								}`}
							>
								<div class="text-xs font-semibold">{tier.label}</div>
								<div class="mt-0.5 font-mono text-xs text-slate-400">{tier.rate} sat/vB</div>
							</button>
						{/each}

						<button
							type="button"
							onclick={() => (feeTier = 'custom')}
							class={`cursor-pointer rounded-xl border p-3 text-left ${
								feeTier === 'custom'
									? 'border-amber-400/70 bg-amber-500/10 text-white'
									: 'border-white/10 bg-[#0d1018] text-slate-300 hover:border-white/20'
							}`}
						>
							<div class="text-xs font-semibold">Custom</div>
							<div class="mt-0.5 font-mono text-xs text-slate-400">{activeFeeRate} sat/vB</div>
						</button>
					</div>

					{#if feeTier === 'custom'}
						<div class="pt-2">
							<Input
								bind:value={customFeeRate}
								type="number"
								min="1"
								placeholder="Fee rate in sat/vB"
								class="font-mono text-xs"
							/>
						</div>
					{/if}
				</div>

				{#if stepError}
					<Alert variant="destructive" class="text-xs">{stepError}</Alert>
				{/if}

				<Button size="lg" class="w-full" onclick={buildReview}>
					Review PSBT Transaction
					<ArrowRight class="h-4 w-4" />
				</Button>
			</Card>
		{:else if step === 'review' && reviewPsbt}
			<Card class="space-y-5 p-6">
				<div class="flex items-center justify-between">
					<button
						type="button"
						onclick={() => (step = 'fee')}
						class="inline-flex cursor-pointer items-center gap-1 text-xs text-slate-400 hover:text-white"
					>
						<ArrowLeft class="h-3.5 w-3.5" />
						Edit Fee
					</button>
					<Badge>Unsigned PSBT Ready</Badge>
				</div>

				<div>
					<h2 class="text-lg font-bold text-white">4. Review & Sign Locally</h2>
					<p class="mt-0.5 text-xs text-slate-400">
						Verify every input, output, and fee before signing in your browser.
					</p>
				</div>

				<div class="space-y-2.5 rounded-xl border border-white/10 bg-[#0d1018] p-4 text-xs">
					<div class="flex justify-between gap-4">
						<span class="text-slate-400">Recipient</span>
						<span class="text-right font-mono break-all text-slate-100">
							{reviewPsbt.plan.recipientAddress}
						</span>
					</div>
					<div class="flex justify-between gap-4">
						<span class="text-slate-400">Amount</span>
						<span class="font-mono font-semibold text-white">
							{formatBtc(reviewPsbt.plan.sendAmountSats)} BTC ({formatSats(
								reviewPsbt.plan.sendAmountSats
							)})
						</span>
					</div>
					<div class="flex justify-between gap-4">
						<span class="text-slate-400">Network Fee ({reviewPsbt.plan.feeRateSatVb} sat/vB)</span>
						<span class="font-mono text-amber-300">
							{formatBtc(reviewPsbt.plan.feeSats)} BTC ({formatSats(reviewPsbt.plan.feeSats)})
						</span>
					</div>
					{#if reviewPsbt.plan.changeAddress}
						<div class="flex justify-between gap-4">
							<span class="text-slate-400">Change Output (Own)</span>
							<span class="font-mono text-emerald-300">
								{formatBtc(reviewPsbt.plan.changeAmountSats)} BTC → {truncateMiddle(
									reviewPsbt.plan.changeAddress,
									10,
									8
								)}
							</span>
						</div>
					{/if}
					<div class="flex justify-between gap-4 border-t border-white/8 pt-2.5">
						<span class="font-semibold text-slate-300">Selected Inputs</span>
						<span class="font-mono text-slate-300">
							{reviewPsbt.plan.selectedUtxos.length} UTXO(s)
						</span>
					</div>
					<div class="flex justify-between gap-4">
						<span class="font-semibold text-slate-300">Total Deducted</span>
						<span class="font-mono font-bold text-white">
							{formatBtc(reviewPsbt.plan.sendAmountSats + reviewPsbt.plan.feeSats)} BTC
						</span>
					</div>
				</div>

				<form onsubmit={(e) => void handleSignAndBroadcast(e)} class="space-y-3">
					<div class="space-y-1.5">
						<label for="sign-pass" class="text-xs font-medium text-slate-300">
							Confirm Password to Sign Locally
						</label>
						<Input
							id="sign-pass"
							type="password"
							bind:value={passwordInput}
							placeholder="Enter vault password"
							required
						/>
					</div>

					{#if stepError}
						<Alert variant="destructive" class="text-xs">{stepError}</Alert>
					{/if}

					<Button type="submit" size="lg" class="w-full" disabled={sending}>
						<ShieldCheck class="h-4 w-4" />
						{sending ? 'Signing & Broadcasting...' : 'Approve, Sign & Broadcast'}
					</Button>
				</form>
			</Card>
		{:else if step === 'success'}
			{@const explorerUrl = broadcastTxid
				? getExplorerTxUrl(walletStore.activeNetwork, broadcastTxid)
				: null}
			<Card class="space-y-5 p-6 text-center">
				<div
					class="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-emerald-500/15 text-emerald-400"
				>
					<CheckCircle2 class="h-8 w-8" />
				</div>

				<div>
					<h2 class="text-xl font-bold text-white">
						{offlineSignedOnly
							? 'Transaction Signed Locally (Not Broadcast)'
							: 'Transaction Broadcast'}
					</h2>
					<p class="mt-1 text-xs text-slate-400">
						{offlineSignedOnly
							? 'Go API is offline. Copy the signed raw hex below to broadcast via Bitcoin Core.'
							: 'Submitted to Bitcoin Core mempool and awaiting confirmation.'}
					</p>
				</div>

				{#if broadcastTxid}
					<div class="rounded-xl border border-white/10 bg-[#0d1018] p-3.5 text-left">
						<div class="text-[11px] text-slate-400">TXID</div>
						<div class="mt-1 font-mono text-xs break-all text-slate-100">{broadcastTxid}</div>
					</div>
				{/if}

				{#if offlineSignedOnly && broadcastRawHex}
					<div class="rounded-xl border border-amber-500/25 bg-[#0d1018] p-3.5 text-left">
						<div class="text-[11px] text-amber-300">Signed Raw Transaction Hex</div>
						<div class="mt-1 max-h-28 overflow-auto font-mono text-[11px] break-all text-slate-300">
							{broadcastRawHex}
						</div>
					</div>
				{/if}

				<div class="flex flex-col gap-2.5 sm:flex-row">
					{#if broadcastTxid && !offlineSignedOnly}
						<a href={resolve('/activity/[txid]', { txid: broadcastTxid })} class="flex-1">
							<Button variant="secondary" size="lg" class="w-full">View Activity Detail</Button>
						</a>
					{/if}
					{#if explorerUrl && !offlineSignedOnly}
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
						<a href={explorerUrl} target="_blank" rel="external noopener noreferrer" class="flex-1">
							<Button variant="outline" size="lg" class="w-full">View on Explorer</Button>
						</a>
					{/if}
					<Button size="lg" class="flex-1" onclick={resetWizard}>Done</Button>
				</div>
			</Card>
		{/if}
	</div>

	<Dialog
		bind:open={utxoDialogOpen}
		title="UTXO Coin Control"
		description="Optionally pick specific confirmed unlocked UTXOs."
	>
		<div class="max-h-72 space-y-2 overflow-y-auto">
			{#if spendableUtxos.length === 0}
				<p class="text-xs text-slate-400">No UTXOs loaded from node.</p>
			{:else}
				{#each spendableUtxos as utxo (outpointKey(utxo.txid, utxo.vout))}
					{@const key = outpointKey(utxo.txid, utxo.vout)}
					{@const disabled = utxo.isSpent || utxo.isLocked || !utxo.isConfirmed}
					<label
						class={`flex items-center justify-between rounded-xl border p-3 text-xs ${
							disabled
								? 'border-white/5 opacity-50'
								: 'cursor-pointer border-white/10 hover:border-amber-400/40'
						}`}
					>
						<div class="flex items-center gap-2.5">
							<input
								type="checkbox"
								{disabled}
								checked={selectedOutpoints.includes(key)}
								onchange={() => toggleOutpoint(key)}
								class="accent-amber-500"
							/>
							<div>
								<div class="font-mono text-slate-200">
									{truncateMiddle(utxo.txid, 8, 6)}:{utxo.vout}
								</div>
								<div class="text-[11px] text-slate-500">
									{utxo.isLocked ? 'Locked' : utxo.isConfirmed ? 'Confirmed' : 'Pending'}
								</div>
							</div>
						</div>
						<span class="font-mono font-semibold text-white">{formatSats(utxo.valueSats)}</span>
					</label>
				{/each}
			{/if}
		</div>
	</Dialog>

	<Dialog
		bind:open={qrDialogOpen}
		title="Scan Bitcoin QR Code"
		description="Scan via webcam or upload a QR image."
	>
		<div class="space-y-4">
			<div class="overflow-hidden rounded-xl border border-white/10 bg-black">
				<video bind:this={videoEl} class="aspect-video w-full object-cover" muted playsinline
				></video>
			</div>
			{#if qrStatus}
				<Alert variant="warning" class="text-xs">{qrStatus}</Alert>
			{/if}
			<div class="flex flex-wrap gap-2">
				<Button variant="secondary" size="sm" onclick={() => void startCameraQrScan()}>
					<Camera class="h-3.5 w-3.5" />
					Start Camera
				</Button>
				<label
					class="inline-flex cursor-pointer items-center gap-2 rounded-xl border border-white/12 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-white/6"
				>
					<Upload class="h-3.5 w-3.5" />
					Upload QR Image
					<input
						type="file"
						accept="image/*"
						class="hidden"
						onchange={(e) => void handleQrImageUpload(e)}
					/>
				</label>
			</div>
		</div>
	</Dialog>
</AppShell>
