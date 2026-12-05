import type { BitcoinNetwork } from '#lib/bitcoin/networks.ts';
import { WsEventSchema, type WsEventDto } from './schemas.ts';

export type WsConnectionState = 'disconnected' | 'connecting' | 'connected' | 'reconnecting';

export interface WalletWsCallbacks {
	onStateChange: (state: WsConnectionState) => void;
	onEvent: (event: WsEventDto) => void;
	onReconnectSnapshotNeeded: () => void;
}

export class WalletWsClient {
	private socket: WebSocket | null = null;
	private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
	private pingTimer: ReturnType<typeof setInterval> | null = null;
	private backoffMs = 500;
	private stopped = false;
	private hasConnectedOnce = false;
	private walletId: string | null = null;
	private network: BitcoinNetwork = 'regtest';

	constructor(private readonly callbacks: WalletWsCallbacks) {}

	connect(walletId: string, network: BitcoinNetwork): void {
		if (typeof window === 'undefined') return;
		const targetChanged = this.walletId !== walletId || this.network !== network;
		this.walletId = walletId;
		this.network = network;
		this.stopped = false;

		if (this.socket && !targetChanged && this.socket.readyState <= WebSocket.OPEN) {
			return;
		}

		this.teardownSocketOnly();
		this.openSocket();
	}

	disconnect(): void {
		this.stopped = true;
		this.hasConnectedOnce = false;
		this.clearTimers();
		this.teardownSocketOnly();
		this.callbacks.onStateChange('disconnected');
	}

	private openSocket(): void {
		if (this.stopped || !this.walletId) return;

		this.callbacks.onStateChange(this.hasConnectedOnce ? 'reconnecting' : 'connecting');

		const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
		const envWsBase = (import.meta.env.VITE_WS_BASE_URL as string | undefined)?.replace(/\/$/, '');
		const base = envWsBase ?? `${proto}//${window.location.host}/api/v1`;
		const url = `${base}/ws?wallet_id=${encodeURIComponent(this.walletId)}&network=${encodeURIComponent(this.network)}`;

		try {
			const ws = new WebSocket(url);
			this.socket = ws;

			ws.onopen = () => {
				const isReconnect = this.hasConnectedOnce;
				this.hasConnectedOnce = true;
				this.backoffMs = 500;
				this.callbacks.onStateChange('connected');
				this.startPing();
				if (isReconnect) {
					this.callbacks.onReconnectSnapshotNeeded();
				}
			};

			ws.onmessage = (msg) => {
				if (typeof msg.data !== 'string') return;
				try {
					const raw = JSON.parse(msg.data) as unknown;
					if ((raw as { type?: string })?.type === 'pong') return;
					const parsed = WsEventSchema.safeParse(raw);
					if (parsed.success) {
						this.callbacks.onEvent(parsed.data);
					}
				} catch {
					// Ignore malformed keepalive frames
				}
			};

			ws.onclose = () => {
				this.clearPing();
				this.socket = null;
				if (!this.stopped) {
					this.scheduleReconnect();
				}
			};

			ws.onerror = () => {
				ws.close();
			};
		} catch {
			this.scheduleReconnect();
		}
	}

	private scheduleReconnect(): void {
		if (this.stopped || this.reconnectTimer) return;
		this.callbacks.onStateChange('reconnecting');
		const delay = this.backoffMs;
		this.backoffMs = Math.min(this.backoffMs * 2, 5000);
		this.reconnectTimer = setTimeout(() => {
			this.reconnectTimer = null;
			this.openSocket();
		}, delay);
	}

	private startPing(): void {
		this.clearPing();
		this.pingTimer = setInterval(() => {
			if (this.socket?.readyState === WebSocket.OPEN) {
				this.socket.send(JSON.stringify({ type: 'ping' }));
			}
		}, 20_000);
	}

	private clearPing(): void {
		if (this.pingTimer) {
			clearInterval(this.pingTimer);
			this.pingTimer = null;
		}
	}

	private clearTimers(): void {
		this.clearPing();
		if (this.reconnectTimer) {
			clearTimeout(this.reconnectTimer);
			this.reconnectTimer = null;
		}
	}

	private teardownSocketOnly(): void {
		this.clearTimers();
		if (this.socket) {
			this.socket.onopen = null;
			this.socket.onmessage = null;
			this.socket.onclose = null;
			this.socket.onerror = null;
			this.socket.close();
			this.socket = null;
		}
	}
}
