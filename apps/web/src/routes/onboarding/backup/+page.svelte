<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { ArrowLeft, ShieldAlert, ArrowRight } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import MnemonicGrid from '#lib/components/wallet/MnemonicGrid.svelte';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';

	const draft = walletStore.getOnboardingDraft();
	const words = $derived(draft ? draft.split(' ') : []);
	let backedUpConfirmed = $state(false);

	$effect(() => {
		if (!draft) {
			void goto(resolve('/onboarding/create'), { replaceState: true });
		}
	});
</script>

<div class="flex min-h-screen flex-col items-center justify-center bg-[#0b0d12] px-4 py-10">
	<div class="w-full max-w-xl space-y-5">
		<a
			href={resolve('/onboarding/create')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back
		</a>

		<Card class="space-y-5 p-6">
			<div>
				<h1 class="text-xl font-bold text-white">Secret Recovery Phrase</h1>
				<p class="mt-1 text-xs text-slate-400">
					Step 2 of 4 — Write down these {words.length} words in exact order and store them offline.
				</p>
			</div>

			<Alert variant="destructive">
				<div class="flex items-start gap-2.5">
					<ShieldAlert class="mt-0.5 h-4 w-4 shrink-0" />
					<p class="text-xs leading-relaxed">
						<strong>Critical warning:</strong> Anyone with this recovery phrase controls your Bitcoin.
						If you lose this seed phrase and backup, you permanently lose access to your wallet.
					</p>
				</div>
			</Alert>

			{#if words.length > 0}
				<MnemonicGrid {words} />
			{/if}

			<label
				class="flex cursor-pointer items-start gap-3 rounded-xl border border-white/10 bg-[#0d1018] p-3.5 text-xs text-slate-300"
			>
				<input
					type="checkbox"
					bind:checked={backedUpConfirmed}
					class="mt-0.5 h-4 w-4 accent-amber-500"
				/>
				<span>
					I have written down my {words.length}-word recovery phrase offline and understand that
					losing it means permanent loss of funds.
				</span>
			</label>

			<Button
				size="lg"
				class="w-full"
				disabled={!backedUpConfirmed || words.length === 0}
				onclick={() => void goto(resolve('/onboarding/verify'))}
			>
				Verify Recovery Phrase
				<ArrowRight class="h-4 w-4" />
			</Button>
		</Card>
	</div>
</div>
