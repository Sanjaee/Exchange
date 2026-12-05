<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { ArrowLeft, Download, ArrowRight } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import {
		getMnemonicWordSuggestions,
		normalizeMnemonic,
		validateWalletMnemonic,
		type MnemonicWordCount
	} from '#lib/bitcoin/mnemonic.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';

	let targetLength = $state<MnemonicWordCount>(12);
	let rawPhrase = $state('');
	let wordList = $state<string[]>(Array.from({ length: 12 }, () => ''));
	let activeWordIndex = $state<number | null>(null);
	let errorMsg = $state<string | null>(null);

	const combinedPhrase = $derived(normalizeMnemonic(wordList.slice(0, targetLength).join(' ')));
	const validation = $derived(validateWalletMnemonic(combinedPhrase));
	const suggestions = $derived.by(() => {
		if (activeWordIndex === null) return [];
		return getMnemonicWordSuggestions(wordList[activeWordIndex] ?? '', 6);
	});

	function switchLength(count: MnemonicWordCount) {
		targetLength = count;
		const next = Array.from({ length: count }, (_, i) => wordList[i] ?? '');
		wordList = next;
	}

	function handleBulkPaste(text: string) {
		rawPhrase = text;
		const words = normalizeMnemonic(text).split(' ').filter(Boolean);
		if (words.length >= 13 && targetLength !== 24) {
			targetLength = 24;
		} else if (words.length <= 12 && words.length > 0 && targetLength !== 12) {
			targetLength = 12;
		}
		const count = words.length > 12 ? 24 : targetLength;
		wordList = Array.from({ length: count }, (_, i) => words[i] ?? '');
		errorMsg = null;
	}

	function applySuggestion(word: string) {
		if (activeWordIndex === null) return;
		wordList[activeWordIndex] = word;
		wordList = [...wordList];
		activeWordIndex = null;
	}

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		errorMsg = null;
		try {
			walletStore.beginOnboardingImport(combinedPhrase);
			await goto(resolve('/onboarding/password'));
		} catch (err) {
			errorMsg = err instanceof Error ? err.message : 'Invalid recovery phrase.';
		}
	}
</script>

<div class="flex min-h-screen flex-col items-center justify-center bg-[#0b0d12] px-4 py-10">
	<div class="w-full max-w-2xl space-y-5">
		<a
			href={resolve('/onboarding')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back
		</a>

		<Card class="space-y-5 p-6">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<div class="flex items-center gap-3">
					<div
						class="flex h-10 w-10 items-center justify-center rounded-xl bg-amber-500/15 text-amber-400"
					>
						<Download class="h-5 w-5" />
					</div>
					<div>
						<h1 class="text-xl font-bold text-white">Import Existing Wallet</h1>
						<p class="text-xs text-slate-400">
							Enter or paste your 12- or 24-word BIP39 recovery phrase
						</p>
					</div>
				</div>

				<div class="inline-flex rounded-xl border border-white/10 bg-[#0d1018] p-1 text-xs">
					<button
						type="button"
						onclick={() => switchLength(12)}
						class={`cursor-pointer rounded-lg px-3 py-1.5 font-medium ${
							targetLength === 12
								? 'bg-amber-500 text-slate-950'
								: 'text-slate-400 hover:text-white'
						}`}
					>
						12 words
					</button>
					<button
						type="button"
						onclick={() => switchLength(24)}
						class={`cursor-pointer rounded-lg px-3 py-1.5 font-medium ${
							targetLength === 24
								? 'bg-amber-500 text-slate-950'
								: 'text-slate-400 hover:text-white'
						}`}
					>
						24 words
					</button>
				</div>
			</div>

			<div class="space-y-1.5">
				<label for="paste-phrase" class="text-xs font-medium text-slate-300">
					Quick Paste Phrase (optional)
				</label>
				<textarea
					id="paste-phrase"
					rows={2}
					value={rawPhrase}
					oninput={(e) => handleBulkPaste(e.currentTarget.value)}
					placeholder="Paste 12 or 24 space-separated recovery words..."
					class="w-full rounded-xl border border-white/10 bg-[#0d1018] px-3.5 py-2.5 font-mono text-xs text-slate-100 placeholder:text-slate-500 focus:border-amber-400/70 focus:outline-none"
				></textarea>
			</div>

			<form onsubmit={(e) => void handleSubmit(e)} class="space-y-4">
				<div class="grid grid-cols-2 gap-2.5 sm:grid-cols-3">
					{#each wordList.keys() as i (i)}
						<div
							class="flex items-center gap-2 rounded-xl border border-white/10 bg-[#0d1018] px-3 py-2 focus-within:border-amber-400/70"
						>
							<span class="w-5 font-mono text-xs text-slate-500 tabular-nums">{i + 1}.</span>
							<input
								type="text"
								bind:value={wordList[i]}
								onfocus={() => (activeWordIndex = i)}
								placeholder="word"
								autocomplete="off"
								autocapitalize="none"
								spellcheck={false}
								class="w-full bg-transparent font-mono text-xs text-slate-100 placeholder:text-slate-600 focus:outline-none"
							/>
						</div>
					{/each}
				</div>

				{#if suggestions.length > 0}
					<div class="flex flex-wrap items-center gap-1.5">
						<span class="text-[11px] text-slate-400">Suggestions:</span>
						{#each suggestions as suggestion (suggestion)}
							<button
								type="button"
								onclick={() => applySuggestion(suggestion)}
								class="cursor-pointer rounded-lg border border-amber-500/30 bg-amber-500/10 px-2.5 py-1 font-mono text-xs text-amber-200 hover:bg-amber-500/20"
							>
								{suggestion}
							</button>
						{/each}
					</div>
				{/if}

				{#if errorMsg}
					<Alert variant="destructive">{errorMsg}</Alert>
				{:else if combinedPhrase.length > 0 && !validation.valid}
					<Alert variant="warning">{validation.error}</Alert>
				{:else if validation.valid}
					<Alert variant="success">Valid {validation.wordCount}-word BIP39 recovery phrase.</Alert>
				{/if}

				<Button type="submit" size="lg" class="w-full" disabled={!validation.valid}>
					Continue to Set Password
					<ArrowRight class="h-4 w-4" />
				</Button>
			</form>
		</Card>
	</div>
</div>
