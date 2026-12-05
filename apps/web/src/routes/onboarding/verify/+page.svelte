<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { ArrowLeft, CheckCircle2, ArrowRight } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Input from '#lib/components/ui/Input.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import { pickVerificationIndices } from '#lib/bitcoin/mnemonic.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';

	const draft = walletStore.getOnboardingDraft();
	const words = draft ? draft.split(' ') : [];
	const challengeIndices = words.length > 0 ? pickVerificationIndices(words.length, 3) : [];

	let answers = $state<string[]>(challengeIndices.map(() => ''));
	let errorMsg = $state<string | null>(null);

	$effect(() => {
		if (!draft) {
			void goto(resolve('/onboarding/create'), { replaceState: true });
		}
	});

	async function handleVerify(e: SubmitEvent) {
		e.preventDefault();
		errorMsg = null;

		for (let i = 0; i < challengeIndices.length; i++) {
			const idx = challengeIndices[i];
			const entered = (answers[i] ?? '').trim().toLowerCase();
			if (entered !== words[idx]) {
				errorMsg = `Word #${idx + 1} does not match your generated recovery phrase.`;
				return;
			}
		}

		await goto(resolve('/onboarding/password'));
	}
</script>

<div class="flex min-h-screen flex-col items-center justify-center bg-[#0b0d12] px-4 py-10">
	<div class="w-full max-w-lg space-y-5">
		<a
			href={resolve('/onboarding/backup')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back to Backup
		</a>

		<Card class="space-y-5 p-6">
			<div class="flex items-center gap-3">
				<div
					class="flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400"
				>
					<CheckCircle2 class="h-5 w-5" />
				</div>
				<div>
					<h1 class="text-xl font-bold text-white">Verify Recovery Phrase</h1>
					<p class="text-xs text-slate-400">
						Step 3 of 4 — Confirm the requested words from your backup
					</p>
				</div>
			</div>

			<form onsubmit={(e) => void handleVerify(e)} class="space-y-4">
				{#each challengeIndices as idx, i (idx)}
					<div class="space-y-1.5">
						<label for={`word-${idx}`} class="text-xs font-medium text-slate-300">
							Word #{idx + 1}
						</label>
						<Input
							id={`word-${idx}`}
							bind:value={answers[i]}
							placeholder={`Enter word #${idx + 1}`}
							autocomplete="off"
							autocapitalize="none"
							spellcheck={false}
						/>
					</div>
				{/each}

				{#if errorMsg}
					<Alert variant="destructive">{errorMsg}</Alert>
				{/if}

				<Button type="submit" size="lg" class="w-full">
					Continue to Password
					<ArrowRight class="h-4 w-4" />
				</Button>
			</form>
		</Card>
	</div>
</div>
