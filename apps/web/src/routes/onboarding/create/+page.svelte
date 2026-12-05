<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { ArrowLeft, KeyRound, ShieldAlert, ArrowRight } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import type { MnemonicWordCount } from '#lib/bitcoin/mnemonic.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';

	let wordCount = $state<MnemonicWordCount>(12);

	async function handleGenerate() {
		walletStore.beginOnboardingCreate(wordCount);
		await goto(resolve('/onboarding/backup'));
	}
</script>

<div class="flex min-h-screen flex-col items-center justify-center bg-[#0b0d12] px-4 py-10">
	<div class="w-full max-w-lg space-y-5">
		<a
			href={resolve('/onboarding')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back
		</a>

		<Card class="space-y-5 p-6">
			<div class="flex items-center gap-3">
				<div
					class="flex h-10 w-10 items-center justify-center rounded-xl bg-amber-500/15 text-amber-400"
				>
					<KeyRound class="h-5 w-5" />
				</div>
				<div>
					<h1 class="text-xl font-bold text-white">Create New Wallet</h1>
					<p class="text-xs text-slate-400">Step 1 of 4 — Generate BIP39 entropy locally</p>
				</div>
			</div>

			<div class="space-y-2">
				<div class="text-xs font-medium text-slate-300">Recovery Phrase Length</div>
				<div class="grid grid-cols-2 gap-3">
					<button
						type="button"
						onclick={() => (wordCount = 12)}
						class={`cursor-pointer rounded-xl border p-3.5 text-left transition-all ${
							wordCount === 12
								? 'border-amber-400/70 bg-amber-500/10 text-white'
								: 'border-white/10 bg-[#0d1018] text-slate-400 hover:border-white/20'
						}`}
					>
						<div class="text-sm font-semibold">12 Words</div>
						<div class="mt-0.5 text-xs text-slate-400">128-bit entropy (Standard)</div>
					</button>
					<button
						type="button"
						onclick={() => (wordCount = 24)}
						class={`cursor-pointer rounded-xl border p-3.5 text-left transition-all ${
							wordCount === 24
								? 'border-amber-400/70 bg-amber-500/10 text-white'
								: 'border-white/10 bg-[#0d1018] text-slate-400 hover:border-white/20'
						}`}
					>
						<div class="text-sm font-semibold">24 Words</div>
						<div class="mt-0.5 text-xs text-slate-400">256-bit entropy (Maximum)</div>
					</button>
				</div>
			</div>

			<Alert variant="warning">
				<div class="flex items-start gap-2.5">
					<ShieldAlert class="mt-0.5 h-4 w-4 shrink-0" />
					<p class="text-xs leading-relaxed">
						Your phrase is generated strictly using your browser's secure random generator (<code
							class="font-mono"
						>
							crypto.getRandomValues
						</code>). It is never transmitted to the Go backend.
					</p>
				</div>
			</Alert>

			<Button size="lg" class="w-full" onclick={() => void handleGenerate()}>
				Generate Recovery Phrase
				<ArrowRight class="h-4 w-4" />
			</Button>
		</Card>
	</div>
</div>
