<script lang="ts">
	import { resolve } from '$app/paths';
	import { Bitcoin, Plus, Download, ShieldCheck, ArrowRight } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import NetworkBadge from '#lib/components/wallet/NetworkBadge.svelte';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
</script>

<div class="flex min-h-screen flex-col items-center justify-center bg-[#0b0d12] px-4 py-12">
	<div class="w-full max-w-lg space-y-6">
		<div class="flex flex-col items-center text-center">
			<div
				class="mb-4 flex h-16 w-16 items-center justify-center rounded-3xl bg-amber-500/15 text-amber-400 ring-1 ring-amber-500/30"
			>
				<Bitcoin class="h-8 w-8" />
			</div>
			<div class="mb-3">
				<NetworkBadge network={walletStore.activeNetwork} href="/onboarding" />
			</div>
			<h1 class="text-3xl font-bold tracking-tight text-white">SatsVault</h1>
			<p class="mt-2 max-w-md text-sm text-slate-400">
				Non-custodial, Bitcoin-only self-hosted wallet. Your recovery phrase and private keys never
				leave this browser.
			</p>
		</div>

		<Card class="space-y-3 p-6">
			<a href={resolve('/onboarding/create')} class="block">
				<Button variant="default" size="lg" class="w-full justify-between px-5">
					<span class="flex items-center gap-2.5">
						<Plus class="h-4 w-4" />
						Create a New Wallet
					</span>
					<ArrowRight class="h-4 w-4" />
				</Button>
			</a>

			<a href={resolve('/onboarding/import')} class="block">
				<Button variant="secondary" size="lg" class="w-full justify-between px-5">
					<span class="flex items-center gap-2.5">
						<Download class="h-4 w-4 text-amber-400" />
						I Already Have a Wallet
					</span>
					<ArrowRight class="h-4 w-4" />
				</Button>
			</a>
		</Card>

		<div
			class="flex items-start gap-3 rounded-2xl border border-white/8 bg-[#121621]/70 p-4 text-xs leading-relaxed text-slate-400"
		>
			<ShieldCheck class="mt-0.5 h-4 w-4 shrink-0 text-emerald-400" />
			<div>
				<span class="font-semibold text-slate-200">Self-custody guarantee:</span> Native SegWit
				BIP84 (<span class="font-mono text-slate-300">bc1q / tb1q / bcrt1q</span>), local PSBT
				signing, and Bitcoin Core verification without fiat noise or third-party custody.
			</div>
		</div>

		{#if walletStore.hasAnyVault}
			<div class="text-center text-xs text-slate-400">
				<a href={resolve('/unlock')} class="text-amber-400 hover:underline">
					Return to existing local vault
				</a>
			</div>
		{/if}
	</div>
</div>
