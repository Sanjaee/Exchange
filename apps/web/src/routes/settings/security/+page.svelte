<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { ArrowLeft, Lock, ShieldAlert, CheckCircle2 } from '@lucide/svelte';
	import { apiClient } from '#lib/api/client.ts';
	import { createAuditEventsQuery, createSnapshotQuery } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import { formatTimestamp } from '#lib/utils.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Input from '#lib/components/ui/Input.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';

	const snapshotQuery = createSnapshotQuery();
	const auditQuery = createAuditEventsQuery();

	let currentPassword = $state('');
	let newPassword = $state('');
	let confirmPassword = $state('');
	let pwdError = $state<string | null>(null);
	let pwdSuccess = $state<string | null>(null);
	let savingPwd = $state(false);

	const lockOptions = [
		{ label: '1 minute', seconds: 60 },
		{ label: '5 minutes', seconds: 300 },
		{ label: '15 minutes', seconds: 900 },
		{ label: '1 hour', seconds: 3600 },
		{ label: 'Manual only', seconds: 0 }
	];

	async function updateAutoLock(seconds: number) {
		walletStore.setAutoLockSeconds(seconds);
		if (walletStore.activeWalletId) {
			try {
				await apiClient.updateSettings(walletStore.activeWalletId, {
					auto_lock_seconds: seconds
				});
			} catch {
				// Local setting applied
			}
		}
	}

	async function handlePasswordChange(e: SubmitEvent) {
		e.preventDefault();
		pwdError = null;
		pwdSuccess = null;

		if (newPassword.length < 8) {
			pwdError = 'New password must be at least 8 characters.';
			return;
		}
		if (newPassword !== confirmPassword) {
			pwdError = 'New passwords do not match.';
			return;
		}

		savingPwd = true;
		try {
			await walletStore.changePassword(currentPassword, newPassword);
			currentPassword = '';
			newPassword = '';
			confirmPassword = '';
			pwdSuccess = 'Vault password updated and local storage re-encrypted.';
		} catch (err) {
			pwdError = err instanceof Error ? err.message : 'Unable to change password.';
		} finally {
			savingPwd = false;
		}
	}

	async function handleLock() {
		walletStore.lockNow();
		await goto(resolve('/unlock'));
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

		<div class="flex items-center justify-between">
			<h1 class="text-2xl font-bold text-white">Security</h1>
			<Button variant="secondary" size="sm" onclick={() => void handleLock()}>
				<Lock class="h-3.5 w-3.5" />
				Lock Now
			</Button>
		</div>

		<Card class="space-y-3 p-5">
			<div>
				<div class="text-sm font-semibold text-white">Auto-Lock Inactivity Timer</div>
				<p class="mt-0.5 text-xs text-slate-400">
					Stays unlocked across page refreshes while active, then locks automatically after
					inactivity or closing this browser tab.
				</p>
			</div>
			<div class="flex flex-wrap gap-2">
				{#each lockOptions as opt (opt.seconds)}
					<button
						type="button"
						onclick={() => void updateAutoLock(opt.seconds)}
						class={`cursor-pointer rounded-xl border px-3 py-1.5 text-xs font-medium ${
							walletStore.autoLockSeconds === opt.seconds
								? 'border-amber-400/70 bg-amber-500/15 text-amber-300'
								: 'border-white/10 bg-[#0d1018] text-slate-300 hover:text-white'
						}`}
					>
						{opt.label}
					</button>
				{/each}
			</div>
		</Card>

		<Card class="space-y-4 p-5">
			<div class="text-sm font-semibold text-white">Change Vault Password</div>
			<form onsubmit={(e) => void handlePasswordChange(e)} class="space-y-3">
				<Input
					type="password"
					bind:value={currentPassword}
					placeholder="Current password"
					required
				/>
				<Input
					type="password"
					bind:value={newPassword}
					placeholder="New password (min 8 chars)"
					required
				/>
				<Input
					type="password"
					bind:value={confirmPassword}
					placeholder="Confirm new password"
					required
				/>

				{#if pwdError}
					<Alert variant="destructive" class="text-xs">{pwdError}</Alert>
				{/if}
				{#if pwdSuccess}
					<Alert variant="success" class="flex items-center gap-2 text-xs">
						<CheckCircle2 class="h-4 w-4" />
						{pwdSuccess}
					</Alert>
				{/if}

				<Button type="submit" size="md" disabled={savingPwd}>
					{savingPwd ? 'Re-encrypting...' : 'Update Password'}
				</Button>
			</form>
		</Card>

		<Alert variant="warning">
			<div class="flex items-start gap-2.5 text-xs leading-relaxed">
				<ShieldAlert class="mt-0.5 h-4 w-4 shrink-0" />
				<div>
					<strong>Web Wallet Threat Model & Hardware Recommendation:</strong> Browser wallets remain
					exposed to malicious browser extensions or compromised host OS environments. Keep
					operational amounts here and use a dedicated <strong>hardware wallet</strong> for long-term
					Mainnet cold storage.
				</div>
			</div>
		</Alert>

		<Card class="space-y-3 p-5">
			<div class="text-sm font-semibold text-white">Recent Audit Events</div>
			{#if (auditQuery.data?.length ?? 0) === 0}
				<p class="text-xs text-slate-400">No backend audit events recorded yet.</p>
			{:else}
				<div class="divide-y divide-white/6 text-xs">
					{#each auditQuery.data ?? [] as evt (evt.id)}
						<div class="flex items-center justify-between py-2">
							<span class="font-mono text-slate-200">{evt.event_type}</span>
							<span class="text-slate-500">{formatTimestamp(evt.created_at)}</span>
						</div>
					{/each}
				</div>
			{/if}
		</Card>
	</div>
</AppShell>
