<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { ArrowLeft, Copy, Check, Plus, Download, Trash2 } from '@lucide/svelte';
	import { createSnapshotQuery } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Input from '#lib/components/ui/Input.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';

	const snapshotQuery = createSnapshotQuery();
	const publicAccount = $derived(walletStore.getPublicAccount());

	let renameInput = $state(walletStore.activeWallet?.label ?? '');
	let copiedXpub = $state(false);
	let deleteOpen = $state(false);
	let deletePassword = $state('');
	let deleteConfirmText = $state('');
	let deleteError = $state<string | null>(null);

	async function handleRename(e: SubmitEvent) {
		e.preventDefault();
		await walletStore.renameActiveWallet(renameInput);
	}

	async function copyText(text: string) {
		await navigator.clipboard.writeText(text);
		copiedXpub = true;
		setTimeout(() => {
			copiedXpub = false;
		}, 2000);
	}

	function handleSwitchWallet(walletId: string) {
		walletStore.switchWallet(walletId);
		void goto(resolve('/unlock'));
	}

	async function handleDeleteWallet() {
		if (!walletStore.activeWalletId || deleteConfirmText.trim() !== 'DELETE') return;
		deleteError = null;
		try {
			await walletStore.deleteLocalWallet(walletStore.activeWalletId, deletePassword);
			deleteOpen = false;
			if (!walletStore.hasAnyVault) {
				await goto(resolve('/onboarding'));
			} else {
				await goto(resolve('/unlock'));
			}
		} catch (err) {
			deleteError = err instanceof Error ? err.message : 'Unable to delete vault.';
		}
	}
</script>

<AppShell nodeConnected={snapshotQuery.data?.network_status.node_connected ?? null}>
	<div class="space-y-5">
		<a
			href={resolve('/settings')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back to Settings
		</a>

		<div class="flex flex-wrap items-center justify-between gap-2">
			<h1 class="text-2xl font-bold text-white">Wallet Management</h1>
			<div class="flex gap-2">
				<a href={resolve('/onboarding/create')}>
					<Button variant="secondary" size="sm">
						<Plus class="h-3.5 w-3.5" />
						New Wallet
					</Button>
				</a>
				<a href={resolve('/onboarding/import')}>
					<Button variant="outline" size="sm">
						<Download class="h-3.5 w-3.5" />
						Import
					</Button>
				</a>
			</div>
		</div>

		<Card class="space-y-3 p-5">
			<div class="text-sm font-semibold text-white">Local Wallets</div>
			<div class="space-y-2">
				{#each walletStore.vaults as v (v.walletId)}
					<div
						class="flex items-center justify-between rounded-xl border border-white/8 bg-[#0d1018] p-3 text-xs"
					>
						<div>
							<div class="font-semibold text-white">{v.label}</div>
							<div class="font-mono text-slate-400">Fingerprint {v.fingerprint}</div>
						</div>
						{#if v.walletId === walletStore.activeWalletId}
							<span class="rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-emerald-300">
								Active
							</span>
						{:else}
							<Button
								variant="secondary"
								size="sm"
								onclick={() => void handleSwitchWallet(v.walletId)}
							>
								Switch
							</Button>
						{/if}
					</div>
				{/each}
			</div>
		</Card>

		<Card class="space-y-4 p-5">
			<div class="text-sm font-semibold text-white">Rename Active Wallet</div>
			<form onsubmit={(e) => void handleRename(e)} class="flex gap-2">
				<Input bind:value={renameInput} placeholder="Wallet label" class="flex-1" />
				<Button type="submit" variant="secondary">Save</Button>
			</form>
		</Card>

		{#if publicAccount}
			<Card class="space-y-3 p-5">
				<div class="flex items-center justify-between">
					<div>
						<div class="text-sm font-semibold text-white">Watch-Only Public Descriptors</div>
						<div class="text-xs text-slate-400">
							Safe to share with watch-only nodes (contains no private keys)
						</div>
					</div>
					<Button
						variant="ghost"
						size="sm"
						onclick={() => void copyText(publicAccount.externalDescriptor)}
					>
						{#if copiedXpub}
							<Check class="h-3.5 w-3.5 text-emerald-400" />
						{:else}
							<Copy class="h-3.5 w-3.5" />
						{/if}
						Copy Descriptor
					</Button>
				</div>
				<div class="space-y-2 font-mono text-[11px] break-all text-slate-300">
					<div class="rounded-xl border border-white/8 bg-[#0d1018] p-3">
						<div class="mb-1 text-slate-500">External (Receive 0/*)</div>
						{publicAccount.externalDescriptor}
					</div>
					<div class="rounded-xl border border-white/8 bg-[#0d1018] p-3">
						<div class="mb-1 text-slate-500">Internal (Change 1/*)</div>
						{publicAccount.internalDescriptor}
					</div>
				</div>
			</Card>
		{/if}

		<Card class="border-red-500/20 p-5">
			<div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
				<div>
					<div class="text-sm font-semibold text-red-300">Forget Local Wallet Vault</div>
					<div class="text-xs text-slate-400">
						Removes encrypted storage from this browser. Ensure your recovery phrase is backed up.
					</div>
				</div>
				<Button variant="destructive" size="sm" onclick={() => (deleteOpen = true)}>
					<Trash2 class="h-3.5 w-3.5" />
					Remove Wallet
				</Button>
			</div>
		</Card>
	</div>

	<Dialog
		bind:open={deleteOpen}
		title="Remove Local Wallet"
		description="Confirm password and type DELETE to proceed."
	>
		<div class="space-y-3">
			<Input type="password" bind:value={deletePassword} placeholder="Vault password" />
			<Input bind:value={deleteConfirmText} placeholder="Type DELETE" />
			{#if deleteError}
				<Alert variant="destructive" class="text-xs">{deleteError}</Alert>
			{/if}
			<div class="flex justify-end gap-2">
				<Button variant="ghost" size="sm" onclick={() => (deleteOpen = false)}>Cancel</Button>
				<Button
					variant="destructive"
					size="sm"
					disabled={deleteConfirmText.trim() !== 'DELETE'}
					onclick={() => void handleDeleteWallet()}
				>
					Permanently Remove
				</Button>
			</div>
		</div>
	</Dialog>
</AppShell>
