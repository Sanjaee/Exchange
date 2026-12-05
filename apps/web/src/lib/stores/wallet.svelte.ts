import { apiClient } from '#lib/api/client.ts';
import type { WsConnectionState } from '#lib/api/ws.ts';

const browser = typeof window !== 'undefined';
import { deriveBip84Address, type DerivedAddressInfo } from '#lib/bitcoin/address.ts';
import {
	deriveAccountFromSeed,
	zeroBytes,
	type AccountPublicMetadata
} from '#lib/bitcoin/derivation.ts';
import {
	generateWalletMnemonic,
	mnemonicToMasterSeed,
	validateWalletMnemonic,
	type MnemonicWordCount
} from '#lib/bitcoin/mnemonic.ts';
import { DEFAULT_NETWORK, type AddressChain, type BitcoinNetwork } from '#lib/bitcoin/networks.ts';
import {
	signAndFinalizePsbt,
	type SignPsbtParams,
	type SignedTransactionResult
} from '#lib/bitcoin/signer.ts';
import {
	changeVaultPassword,
	createAndStoreVault,
	deleteVault,
	listVaultMetadata,
	unlockVault,
	updateVaultLabel,
	type VaultPublicMetadata
} from '#lib/bitcoin/vault.ts';

const PREFS_STORAGE_KEY = 'btc_wallet_public_prefs_v1';
const WATCH_SESSION_STORAGE_KEY = 'btc_wallet_watch_session_v1';
const ALL_NETWORKS: BitcoinNetwork[] = ['regtest', 'signet', 'mainnet'];
const SESSION_WRITE_THROTTLE_MS = 3_000;

interface PublicPrefs {
	activeWalletId: string | null;
	activeNetwork: BitcoinNetwork;
	displayUnit: 'btc' | 'sats';
	autoLockSeconds: number;
	mainnetAcknowledged: boolean;
	showRegtestQuickPanel: boolean;
	localReceiveIndices: Record<string, number>;
}

interface WatchSessionSnapshot {
	walletId: string;
	lastActivityAt: number;
	expiresAt: number | null;
	accounts: Partial<Record<BitcoinNetwork, AccountPublicMetadata>>;
}

const DEFAULT_PREFS: PublicPrefs = {
	activeWalletId: null,
	activeNetwork: DEFAULT_NETWORK,
	displayUnit: 'btc',
	autoLockSeconds: 300,
	mainnetAcknowledged: false,
	showRegtestQuickPanel: true,
	localReceiveIndices: {}
};

// Ephemeral onboarding draft held strictly in memory until password encryption finishes or cancels.
let onboardingMnemonicDraft: string | null = null;

function loadPublicPrefs(): PublicPrefs {
	if (!browser) return { ...DEFAULT_PREFS };
	try {
		const raw = window.localStorage.getItem(PREFS_STORAGE_KEY);
		if (!raw) return { ...DEFAULT_PREFS };
		const parsed = JSON.parse(raw) as Partial<PublicPrefs>;
		return {
			...DEFAULT_PREFS,
			...parsed,
			localReceiveIndices: parsed.localReceiveIndices ?? {}
		};
	} catch {
		return { ...DEFAULT_PREFS };
	}
}

function savePublicPrefs(prefs: PublicPrefs): void {
	if (!browser) return;
	window.localStorage.setItem(PREFS_STORAGE_KEY, JSON.stringify(prefs));
}

function loadWatchSession(): WatchSessionSnapshot | null {
	if (!browser) return null;
	try {
		const raw = window.sessionStorage.getItem(WATCH_SESSION_STORAGE_KEY);
		if (!raw) return null;
		const parsed = JSON.parse(raw) as Partial<WatchSessionSnapshot>;
		if (
			typeof parsed.walletId !== 'string' ||
			typeof parsed.lastActivityAt !== 'number' ||
			!parsed.accounts ||
			typeof parsed.accounts !== 'object'
		) {
			return null;
		}
		return {
			walletId: parsed.walletId,
			lastActivityAt: parsed.lastActivityAt,
			expiresAt: typeof parsed.expiresAt === 'number' ? parsed.expiresAt : null,
			accounts: parsed.accounts
		};
	} catch {
		return null;
	}
}

function saveWatchSession(session: WatchSessionSnapshot): void {
	if (!browser) return;
	try {
		window.sessionStorage.setItem(WATCH_SESSION_STORAGE_KEY, JSON.stringify(session));
	} catch {
		// Ignore sessionStorage quota or privacy mode errors cleanly.
	}
}

function clearWatchSession(): void {
	if (!browser) return;
	try {
		window.sessionStorage.removeItem(WATCH_SESSION_STORAGE_KEY);
	} catch {
		// Ignore
	}
}

class WalletSessionStore {
	initialized = $state(false);
	vaults = $state<VaultPublicMetadata[]>([]);
	activeWalletId = $state<string | null>(null);
	isUnlocked = $state(false);
	activeNetwork = $state<BitcoinNetwork>(DEFAULT_NETWORK);
	displayUnit = $state<'btc' | 'sats'>('btc');
	autoLockSeconds = $state(300);
	mainnetAcknowledged = $state(false);
	showRegtestQuickPanel = $state(true);
	wsState = $state<WsConnectionState>('disconnected');
	backendSyncPending = $state(false);
	lastSyncNote = $state<string | null>(null);

	private prefs: PublicPrefs = { ...DEFAULT_PREFS };
	private idleTimer: ReturnType<typeof setTimeout> | null = null;
	private expiryCheckInterval: ReturnType<typeof setInterval> | null = null;
	private sessionExpiresAt: number | null = null;
	private lastSessionPersistAt = 0;
	private publicAccounts = new Map<string, AccountPublicMetadata>();

	get activeWallet(): VaultPublicMetadata | null {
		if (!this.activeWalletId) return null;
		return this.vaults.find((v) => v.walletId === this.activeWalletId) ?? null;
	}

	get hasAnyVault(): boolean {
		return this.vaults.length > 0;
	}

	private indexKey(walletId: string, network: BitcoinNetwork): string {
		return `${walletId}:${network}`;
	}

	getLocalReceiveIndex(walletId = this.activeWalletId, network = this.activeNetwork): number {
		if (!walletId) return 0;
		return this.prefs.localReceiveIndices[this.indexKey(walletId, network)] ?? 0;
	}

	incrementLocalReceiveIndex(): number {
		if (!this.activeWalletId) return 0;
		const key = this.indexKey(this.activeWalletId, this.activeNetwork);
		const next = (this.prefs.localReceiveIndices[key] ?? 0) + 1;
		this.prefs = {
			...this.prefs,
			localReceiveIndices: { ...this.prefs.localReceiveIndices, [key]: next }
		};
		savePublicPrefs(this.prefs);
		return next;
	}

	async initialize(): Promise<void> {
		if (!browser) return;
		const hasSavedPrefs = (() => {
			try {
				return window.localStorage.getItem(PREFS_STORAGE_KEY) !== null;
			} catch {
				return false;
			}
		})();

		this.prefs = loadPublicPrefs();
		this.activeNetwork = this.prefs.activeNetwork;
		this.displayUnit = this.prefs.displayUnit;
		this.autoLockSeconds = this.prefs.autoLockSeconds;
		this.mainnetAcknowledged = this.prefs.mainnetAcknowledged;
		this.showRegtestQuickPanel = this.prefs.showRegtestQuickPanel;

		if (!hasSavedPrefs) {
			try {
				const health = await apiClient.getHealth(2000);
				const backendNet = health.active_networks[0];
				if (
					health.active_networks.length === 1 &&
					(backendNet === 'regtest' || backendNet === 'signet')
				) {
					this.activeNetwork = backendNet;
					this.persistPrefs({ activeNetwork: backendNet });
				}
			} catch {
				// Offline / local preview fallback keeps DEFAULT_NETWORK.
			}
		}

		try {
			this.vaults = await listVaultMetadata();
		} catch {
			this.vaults = [];
		}

		if (
			this.prefs.activeWalletId &&
			this.vaults.some((v) => v.walletId === this.prefs.activeWalletId)
		) {
			this.activeWalletId = this.prefs.activeWalletId;
		} else if (this.vaults[0]) {
			this.activeWalletId = this.vaults[0].walletId;
			this.persistPrefs({ activeWalletId: this.activeWalletId });
		} else {
			this.activeWalletId = null;
		}

		const session = loadWatchSession();
		if (session && this.activeWalletId && session.walletId === this.activeWalletId) {
			const now = Date.now();
			const isActive =
				this.autoLockSeconds <= 0 ||
				(session.expiresAt !== null &&
					now < session.expiresAt &&
					now - session.lastActivityAt < this.autoLockSeconds * 1000);
			if (isActive && session.accounts[this.activeNetwork]) {
				this.publicAccounts.clear();
				for (const net of ALL_NETWORKS) {
					const acc = session.accounts[net];
					if (acc) {
						this.publicAccounts.set(this.indexKey(this.activeWalletId, net), acc);
					}
				}
				this.sessionExpiresAt = this.autoLockSeconds <= 0 ? null : session.expiresAt;
				this.isUnlocked = true;
				this.scheduleIdleLock();
			} else {
				clearWatchSession();
			}
		} else if (session) {
			clearWatchSession();
		}

		this.initialized = true;
	}

	beginOnboardingCreate(wordCount: MnemonicWordCount): string {
		const phrase = generateWalletMnemonic(wordCount);
		onboardingMnemonicDraft = phrase;
		return phrase;
	}

	getOnboardingDraft(): string | null {
		return onboardingMnemonicDraft;
	}

	beginOnboardingImport(phrase: string): string {
		const res = validateWalletMnemonic(phrase);
		if (!res.valid) {
			throw new Error(res.error ?? 'Invalid recovery phrase.');
		}
		onboardingMnemonicDraft = res.normalized;
		return res.normalized;
	}

	clearOnboardingDraft(): void {
		onboardingMnemonicDraft = null;
	}

	async completeOnboarding(label: string, password: string): Promise<VaultPublicMetadata> {
		if (!onboardingMnemonicDraft) {
			throw new Error('Onboarding recovery phrase draft is missing. Please restart onboarding.');
		}

		const mnemonic = onboardingMnemonicDraft;
		const meta = await createAndStoreVault({
			label,
			mnemonic,
			password,
			defaultNetwork: this.activeNetwork
		});

		const seed = await mnemonicToMasterSeed(mnemonic);
		this.publicAccounts.clear();
		try {
			this.cacheAllNetworkAccounts(meta.walletId, seed);
		} finally {
			zeroBytes(seed);
		}
		onboardingMnemonicDraft = null;

		this.vaults = await listVaultMetadata();
		this.activeWalletId = meta.walletId;
		this.isUnlocked = true;
		this.sessionExpiresAt = this.computeExpiresAt();
		this.persistPrefs({ activeWalletId: meta.walletId });
		this.persistActiveWatchSession(true);
		this.scheduleIdleLock();

		await this.ensurePublicAccountSynced(meta.walletId, meta.label, this.activeNetwork, true);
		return meta;
	}

	async unlock(walletId: string, password: string): Promise<void> {
		const mnemonic = await unlockVault(walletId, password);
		const seed = await mnemonicToMasterSeed(mnemonic);

		this.publicAccounts.clear();
		try {
			this.cacheAllNetworkAccounts(walletId, seed);
		} finally {
			zeroBytes(seed);
		}

		this.activeWalletId = walletId;
		this.isUnlocked = true;
		this.sessionExpiresAt = this.computeExpiresAt();
		this.persistPrefs({ activeWalletId: walletId });
		this.persistActiveWatchSession(true);
		this.scheduleIdleLock();

		const meta = this.activeWallet;
		await this.ensurePublicAccountSynced(
			walletId,
			meta?.label ?? 'Main Wallet',
			this.activeNetwork,
			true
		);
	}

	lockNow(): void {
		clearWatchSession();
		this.publicAccounts.clear();
		this.sessionExpiresAt = null;
		this.isUnlocked = false;
		this.clearIdleTimer();
	}

	switchWallet(walletId: string): void {
		if (walletId === this.activeWalletId) return;
		this.lockNow();
		this.activeWalletId = walletId;
		this.persistPrefs({ activeWalletId: walletId });
	}

	getPublicAccount(network: BitcoinNetwork = this.activeNetwork): AccountPublicMetadata | null {
		if (!this.isUnlocked || !this.activeWalletId) {
			return null;
		}
		const cacheKey = this.indexKey(this.activeWalletId, network);
		return this.publicAccounts.get(cacheKey) ?? null;
	}

	deriveLocalAddress(
		chain: AddressChain,
		index: number,
		network: BitcoinNetwork = this.activeNetwork
	): DerivedAddressInfo | null {
		const account = this.getPublicAccount(network);
		if (!account) return null;
		return deriveBip84Address(account.accountXpub, network, chain, index, 0);
	}

	deriveLocalAddressBatch(
		chain: AddressChain,
		count = 20,
		network: BitcoinNetwork = this.activeNetwork
	): DerivedAddressInfo[] {
		const account = this.getPublicAccount(network);
		if (!account) return [];
		return Array.from({ length: count }, (_, idx) =>
			deriveBip84Address(account.accountXpub, network, chain, idx, 0)
		);
	}

	async signPsbtWithPassword(
		password: string,
		params: Omit<SignPsbtParams, 'seed' | 'network'> & { network?: BitcoinNetwork }
	): Promise<SignedTransactionResult> {
		if (!this.isUnlocked || !this.activeWalletId) {
			throw new Error('Wallet is locked. Unlock with your password before signing.');
		}
		if (this.checkSessionExpiry()) {
			throw new Error('Session expired due to inactivity. Please unlock your wallet.');
		}
		this.touchActivity();
		const mnemonic = await unlockVault(this.activeWalletId, password);
		const seed = await mnemonicToMasterSeed(mnemonic);
		try {
			return signAndFinalizePsbt({
				...params,
				seed,
				network: params.network ?? this.activeNetwork
			});
		} finally {
			zeroBytes(seed);
		}
	}

	async verifyPasswordAndRevealMnemonic(password: string): Promise<string> {
		if (!this.activeWalletId) {
			throw new Error('No active wallet selected.');
		}
		return unlockVault(this.activeWalletId, password);
	}

	async changePassword(currentPassword: string, newPassword: string): Promise<void> {
		if (!this.activeWalletId) {
			throw new Error('No active wallet selected.');
		}
		await changeVaultPassword(this.activeWalletId, currentPassword, newPassword);
	}

	async renameActiveWallet(newLabel: string): Promise<void> {
		if (!this.activeWalletId) return;
		const updated = await updateVaultLabel(this.activeWalletId, newLabel);
		this.vaults = await listVaultMetadata();
		try {
			await apiClient.renameWallet(updated.walletId, updated.label);
		} catch {
			// Local label already persisted; backend will reconcile when online.
		}
	}

	async deleteLocalWallet(walletId: string, password: string): Promise<void> {
		// Re-authenticate before permanent local deletion.
		await unlockVault(walletId, password);
		await deleteVault(walletId);
		try {
			await apiClient.deleteWallet(walletId);
		} catch {
			// Ignore if backend is offline.
		}
		if (this.activeWalletId === walletId) {
			this.lockNow();
		}
		this.vaults = await listVaultMetadata();
		const nextId = this.vaults[0]?.walletId ?? null;
		this.activeWalletId = nextId;
		this.persistPrefs({ activeWalletId: nextId });
	}

	async switchNetwork(target: BitcoinNetwork, confirmMainnet = false): Promise<void> {
		if (target === 'mainnet' && !this.mainnetAcknowledged && !confirmMainnet) {
			throw new Error('Explicit Mainnet confirmation is required.');
		}
		const ack = target === 'mainnet' ? true : this.mainnetAcknowledged;
		this.activeNetwork = target;
		this.mainnetAcknowledged = ack;
		this.persistPrefs({
			activeNetwork: target,
			mainnetAcknowledged: ack
		});

		if (this.activeWalletId && this.isUnlocked) {
			const meta = this.activeWallet;
			await this.ensurePublicAccountSynced(
				this.activeWalletId,
				meta?.label ?? 'Main Wallet',
				target,
				false
			);
			try {
				await apiClient.updateSettings(this.activeWalletId, {
					active_network: target,
					confirm_mainnet: target === 'mainnet'
				});
			} catch {
				// Non-fatal while offline
			}
		}
	}

	setDisplayUnit(unit: 'btc' | 'sats'): void {
		this.displayUnit = unit;
		this.persistPrefs({ displayUnit: unit });
	}

	setAutoLockSeconds(seconds: number): void {
		this.autoLockSeconds = seconds;
		this.persistPrefs({ autoLockSeconds: seconds });
		if (this.isUnlocked) {
			this.sessionExpiresAt = this.computeExpiresAt();
			this.persistActiveWatchSession(true);
			this.scheduleIdleLock();
		}
	}

	setShowRegtestQuickPanel(show: boolean): void {
		this.showRegtestQuickPanel = show;
		this.persistPrefs({ showRegtestQuickPanel: show });
	}

	checkSessionExpiry(): boolean {
		if (!this.isUnlocked) return false;
		if (this.sessionExpiresAt !== null && Date.now() >= this.sessionExpiresAt) {
			this.lockNow();
			return true;
		}
		return false;
	}

	touchActivity(): void {
		if (!this.isUnlocked) return;
		if (this.checkSessionExpiry()) return;
		this.sessionExpiresAt = this.computeExpiresAt();
		this.persistActiveWatchSession(false);
		this.scheduleIdleLock();
	}

	async syncWatchOnlyRegistration(): Promise<void> {
		if (!this.activeWalletId || !this.isUnlocked) return;
		const meta = this.activeWallet;
		await this.ensurePublicAccountSynced(
			this.activeWalletId,
			meta?.label ?? 'Main Wallet',
			this.activeNetwork,
			true
		);
	}

	private async ensurePublicAccountSynced(
		walletId: string,
		label: string,
		network: BitcoinNetwork,
		initialRegistration: boolean
	): Promise<void> {
		const account = this.getPublicAccount(network);
		if (!account) return;

		try {
			if (initialRegistration) {
				await apiClient.registerWallet({
					wallet_id: walletId,
					label,
					fingerprint: account.fingerprint,
					network,
					account_xpub: account.accountXpub,
					external_descriptor: account.externalDescriptor,
					internal_descriptor: account.internalDescriptor,
					gap_limit: 20
				});
			} else {
				await apiClient.attachNetworkDescriptor(walletId, {
					network,
					account_xpub: account.accountXpub,
					external_descriptor: account.externalDescriptor,
					internal_descriptor: account.internalDescriptor,
					gap_limit: 20
				});
			}
			this.backendSyncPending = false;
			this.lastSyncNote = null;
		} catch {
			this.backendSyncPending = true;
			this.lastSyncNote =
				'Watch-only metadata queued locally; Go API will sync once backend is running.';
		}
	}

	private computeExpiresAt(now = Date.now()): number | null {
		return this.autoLockSeconds > 0 ? now + this.autoLockSeconds * 1000 : null;
	}

	private cacheAllNetworkAccounts(walletId: string, seed: Uint8Array): void {
		for (const net of ALL_NETWORKS) {
			const derived = deriveAccountFromSeed(seed, net, 0);
			this.publicAccounts.set(this.indexKey(walletId, net), derived);
		}
	}

	private persistActiveWatchSession(force = false): void {
		if (!browser || !this.isUnlocked || !this.activeWalletId) return;
		const now = Date.now();
		if (!force && now - this.lastSessionPersistAt < SESSION_WRITE_THROTTLE_MS) return;

		const accounts: Partial<Record<BitcoinNetwork, AccountPublicMetadata>> = {};
		for (const net of ALL_NETWORKS) {
			const acc = this.publicAccounts.get(this.indexKey(this.activeWalletId, net));
			if (acc) accounts[net] = acc;
		}

		this.lastSessionPersistAt = now;
		saveWatchSession({
			walletId: this.activeWalletId,
			lastActivityAt: now,
			expiresAt: this.sessionExpiresAt,
			accounts
		});
	}

	private persistPrefs(patch: Partial<PublicPrefs>): void {
		this.prefs = { ...this.prefs, ...patch };
		savePublicPrefs(this.prefs);
	}

	private clearIdleTimer(): void {
		if (this.idleTimer) {
			clearTimeout(this.idleTimer);
			this.idleTimer = null;
		}
		if (this.expiryCheckInterval) {
			clearInterval(this.expiryCheckInterval);
			this.expiryCheckInterval = null;
		}
	}

	private scheduleIdleLock(): void {
		this.clearIdleTimer();
		if (
			!browser ||
			!this.isUnlocked ||
			this.autoLockSeconds <= 0 ||
			this.sessionExpiresAt === null
		) {
			return;
		}
		const remainingMs = Math.max(0, this.sessionExpiresAt - Date.now());
		if (remainingMs === 0) {
			this.lockNow();
			return;
		}
		this.idleTimer = setTimeout(() => {
			this.checkSessionExpiry();
		}, remainingMs);
		this.expiryCheckInterval = setInterval(() => {
			this.checkSessionExpiry();
		}, 5_000);
	}
}

export const walletStore = new WalletSessionStore();
