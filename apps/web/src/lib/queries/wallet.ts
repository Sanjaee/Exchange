import { QueryClient } from '@tanstack/query-core';
import { createQuery } from '@tanstack/svelte-query';
import { apiClient, ApiError, ApiUnavailableError } from '#lib/api/client.ts';
import type { BitcoinNetwork } from '#lib/bitcoin/networks.ts';
import { walletStore } from '#lib/stores/wallet.svelte.ts';

export const appQueryClient = new QueryClient({
	defaultOptions: {
		queries: {
			retry: (failureCount, err) => !(err instanceof ApiUnavailableError) && failureCount < 1,
			staleTime: 2_000,
			refetchOnMount: 'always',
			refetchOnWindowFocus: false
		}
	}
});

export function invalidateWalletQueries(walletId: string | null, network: BitcoinNetwork): void {
	if (!walletId) return;
	void appQueryClient.invalidateQueries({ queryKey: ['wallet', walletId, network] });
	void appQueryClient.invalidateQueries({ queryKey: ['fees', network] });
}

export function createSnapshotQuery() {
	return createQuery(
		() => {
			const walletId = walletStore.activeWalletId;
			const network = walletStore.activeNetwork;
			const unlocked = walletStore.isUnlocked;
			return {
				queryKey: ['wallet', walletId, network, 'snapshot'] as const,
				enabled: Boolean(walletId && unlocked),
				queryFn: async () => {
					if (!walletId) throw new Error('No active wallet');
					try {
						return await apiClient.getSnapshot(walletId, network);
					} catch (err) {
						if (err instanceof ApiError && err.status === 404) {
							await walletStore.syncWatchOnlyRegistration();
							return apiClient.getSnapshot(walletId, network);
						}
						throw err;
					}
				}
			};
		},
		() => appQueryClient
	);
}

export function createFeeEstimateQuery() {
	return createQuery(
		() => {
			const network = walletStore.activeNetwork;
			const unlocked = walletStore.isUnlocked;
			return {
				queryKey: ['fees', network] as const,
				enabled: unlocked,
				queryFn: () => apiClient.estimateFees(network)
			};
		},
		() => appQueryClient
	);
}

export function createAddressesQuery(chain: () => 'external' | 'internal') {
	return createQuery(
		() => {
			const walletId = walletStore.activeWalletId;
			const network = walletStore.activeNetwork;
			const unlocked = walletStore.isUnlocked;
			const c = chain();
			return {
				queryKey: ['wallet', walletId, network, 'addresses', c] as const,
				enabled: Boolean(walletId && unlocked),
				queryFn: () => apiClient.getAddresses(walletId!, network, c)
			};
		},
		() => appQueryClient
	);
}

export function createTransactionsQuery(status: () => string) {
	return createQuery(
		() => {
			const walletId = walletStore.activeWalletId;
			const network = walletStore.activeNetwork;
			const unlocked = walletStore.isUnlocked;
			const s = status();
			return {
				queryKey: ['wallet', walletId, network, 'transactions', s] as const,
				enabled: Boolean(walletId && unlocked),
				queryFn: () => apiClient.getTransactions(walletId!, network, s)
			};
		},
		() => appQueryClient
	);
}

export function createTxDetailQuery(txid: () => string) {
	return createQuery(
		() => {
			const walletId = walletStore.activeWalletId;
			const network = walletStore.activeNetwork;
			const unlocked = walletStore.isUnlocked;
			const id = txid();
			return {
				queryKey: ['wallet', walletId, network, 'tx', id] as const,
				enabled: Boolean(walletId && unlocked && id),
				queryFn: () => apiClient.getTransactionDetail(walletId!, id, network)
			};
		},
		() => appQueryClient
	);
}

export function createAuditEventsQuery() {
	return createQuery(
		() => {
			const walletId = walletStore.activeWalletId;
			const network = walletStore.activeNetwork;
			const unlocked = walletStore.isUnlocked;
			return {
				queryKey: ['wallet', walletId, network, 'audit'] as const,
				enabled: Boolean(walletId && unlocked),
				queryFn: () => apiClient.getAuditEvents(walletId!, network)
			};
		},
		() => appQueryClient
	);
}
