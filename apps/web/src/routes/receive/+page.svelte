<script lang="ts">
	import QRCode from 'qrcode';
	import { Copy, Check, PlusCircle, ShieldCheck, ArrowDownLeft } from '@lucide/svelte';
	import { apiClient, ApiUnavailableError } from '#lib/api/client.ts';
	import {
		createAddressesQuery,
		createSnapshotQuery,
		invalidateWalletQueries
	} from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import { formatBtc, formatSats, truncateMiddle } from '#lib/utils.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';

	const snapshotQuery = createSnapshotQuery();
	const addressesQuery = createAddressesQuery(() => 'external');

	let manualIndex = $state(walletStore.getLocalReceiveIndex());
	let derivingNext = $state(false);
	let copied = $state(false);
	let qrDataUrl = $state('');
	let actionError = $state<string | null>(null);

	const backendReceive = $derived(snapshotQuery.data?.active_receive_address ?? null);
	const localFallback = $derived(walletStore.deriveLocalAddress('external', manualIndex));

	const activeAddress = $derived(backendReceive?.address ?? localFallback?.address ?? '');
	const activeIndex = $derived(backendReceive?.derivation_index ?? localFallback?.index ?? 0);
	const activePath = $derived(
		backendReceive?.path ?? localFallback?.path ?? `m/84'/1'/0'/0/${activeIndex}`
	);

	const addressHistory = $derived.by(() => {
		if (addressesQuery.data && addressesQuery.data.length > 0) {
			return addressesQuery.data;
		}
		return walletStore.deriveLocalAddressBatch('external', 10).map((d) => ({
			id: `local-${d.index}`,
			network: d.network,
			chain: d.chain,
			derivation_index: d.index,
			address: d.address,
			path: d.path,
			script_pubkey_hex: d.scriptPubKeyHex,
			is_used: false,
			tx_count: 0,
			balance_sats: 0
		}));
	});

	$effect(() => {
		if (!activeAddress) {
			qrDataUrl = '';
			return;
		}
		void QRCode.toDataURL(`bitcoin:${activeAddress}`, {
			width: 220,
			margin: 2,
			color: {
				dark: '#f8fafc',
				light: '#0d1018'
			}
		}).then((url) => {
			qrDataUrl = url;
		});
	});

	async function copyAddress() {
		if (!activeAddress) return;
		await navigator.clipboard.writeText(activeAddress);
		copied = true;
		setTimeout(() => {
			copied = false;
		}, 2000);
	}

	async function handleNextAddress() {
		actionError = null;
		derivingNext = true;
		try {
			if (walletStore.activeWalletId) {
				try {
					const nextAddr = await apiClient.deriveNextAddress(
						walletStore.activeWalletId,
						walletStore.activeNetwork,
						'external'
					);
					manualIndex = nextAddr.derivation_index;
					invalidateWalletQueries(walletStore.activeWalletId, walletStore.activeNetwork);
					return;
				} catch (err) {
					if (!(err instanceof ApiUnavailableError)) {
						throw err;
					}
				}
			}
			manualIndex = walletStore.incrementLocalReceiveIndex();
		} catch (err) {
			actionError = err instanceof Error ? err.message : 'Unable to derive next address.';
		} finally {
			derivingNext = false;
		}
	}
</script>

<AppShell nodeConnected={snapshotQuery.data?.network_status.node_connected ?? null}>
	<div class="space-y-6">
		<div>
			<h1 class="text-2xl font-bold text-white">Receive Bitcoin</h1>
			<p class="mt-1 text-xs text-slate-400">
				Share your BIP84 Native SegWit address for <span
					class="font-semibold text-slate-200 uppercase"
				>
					{walletStore.activeNetwork}
				</span>.
			</p>
		</div>

		<Alert variant="info">
			<div class="flex items-start gap-2.5 text-xs">
				<ShieldCheck class="mt-0.5 h-4 w-4 shrink-0" />
				<span>
					Network guardrail: Only receive <strong>{walletStore.activeNetwork.toUpperCase()}</strong> Bitcoin
					on this address. Sending funds from a different network will fail or result in permanent loss.
				</span>
			</div>
		</Alert>

		{#if (snapshotQuery.data?.balance.pending_sats ?? 0) > 0}
			<Alert variant="warning">
				<div class="flex items-center gap-2 text-xs">
					<ArrowDownLeft class="h-4 w-4" />
					<span>
						Incoming payment detected: <strong>
							{formatBtc(snapshotQuery.data!.balance.pending_sats)} BTC
						</strong> awaiting block confirmation.
					</span>
				</div>
			</Alert>
		{/if}

		<Card class="flex flex-col items-center space-y-5 p-6 text-center">
			{#if qrDataUrl}
				<div class="rounded-2xl border border-white/10 bg-[#0d1018] p-3">
					<img src={qrDataUrl} alt="Bitcoin receive QR code" class="h-52 w-52 rounded-lg" />
				</div>
			{/if}

			<div class="w-full max-w-md space-y-2">
				<div class="flex items-center justify-center gap-2">
					<Badge variant={walletStore.activeNetwork}>{walletStore.activeNetwork}</Badge>
					<Badge>Index #{activeIndex}</Badge>
					<span class="font-mono text-xs text-slate-400">{activePath}</span>
				</div>

				<div
					class="rounded-xl border border-white/10 bg-[#0d1018] p-3.5 font-mono text-xs break-all text-slate-100 select-all"
				>
					{activeAddress}
				</div>
			</div>

			{#if actionError}
				<Alert variant="destructive" class="w-full max-w-md text-left text-xs">{actionError}</Alert>
			{/if}

			<div class="flex w-full max-w-md flex-col gap-2.5 sm:flex-row">
				<Button
					size="lg"
					class="flex-1"
					onclick={() => void copyAddress()}
					disabled={!activeAddress}
				>
					{#if copied}
						<Check class="h-4 w-4" />
						Copied Address
					{:else}
						<Copy class="h-4 w-4" />
						Copy Address
					{/if}
				</Button>
				<Button
					variant="secondary"
					size="lg"
					class="flex-1"
					disabled={derivingNext}
					onclick={() => void handleNextAddress()}
				>
					<PlusCircle class="h-4 w-4" />
					{derivingNext ? 'Deriving...' : 'Next Unused Address'}
				</Button>
			</div>
		</Card>

		<Card class="space-y-3 p-5">
			<div class="flex items-center justify-between">
				<h2 class="text-sm font-semibold text-white">Receive Address History</h2>
				<span class="text-xs text-slate-400">External chain (0/*)</span>
			</div>

			<div class="divide-y divide-white/6">
				{#each addressHistory as row (row.derivation_index)}
					<div class="flex flex-wrap items-center justify-between gap-2 py-2.5 text-xs">
						<div class="flex items-center gap-2.5">
							<span class="w-7 font-mono text-slate-500">#{row.derivation_index}</span>
							<span class="font-mono text-slate-200">{truncateMiddle(row.address, 12, 10)}</span>
						</div>
						<div class="flex items-center gap-2">
							<Badge variant={row.is_used ? 'default' : 'success'}>
								{row.is_used ? 'Used' : 'Unused'}
							</Badge>
							{#if row.balance_sats > 0}
								<span class="font-mono text-slate-300">{formatSats(row.balance_sats)}</span>
							{/if}
						</div>
					</div>
				{/each}
			</div>
		</Card>
	</div>
</AppShell>
