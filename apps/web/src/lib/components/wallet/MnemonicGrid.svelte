<script lang="ts">
	import { Copy, Check, Eye, EyeOff } from '@lucide/svelte';
	import Button from '#lib/components/ui/Button.svelte';

	interface Props {
		words: string[];
		allowCopy?: boolean;
		defaultRevealed?: boolean;
	}

	let { words, allowCopy = true, defaultRevealed = false }: Props = $props();

	let revealed = $derived(defaultRevealed);
	let copied = $state(false);

	async function copyPhrase() {
		await navigator.clipboard.writeText(words.join(' '));
		copied = true;
		setTimeout(() => {
			copied = false;
		}, 2500);
	}
</script>

<div class="space-y-3">
	<div class="relative rounded-2xl border border-white/10 bg-[#0d1018] p-4">
		<div
			class={`grid grid-cols-2 gap-2.5 sm:grid-cols-3 ${revealed ? '' : 'blur-md select-none'}`}
			aria-hidden={!revealed}
		>
			{#each words as word, index (index)}
				<div
					class="flex items-center gap-2 rounded-xl border border-white/8 bg-[#151a27] px-3 py-2 text-sm"
				>
					<span class="w-5 font-mono text-xs text-slate-500 tabular-nums">{index + 1}.</span>
					<span data-testid={`mnemonic-word-${index}`} class="font-mono font-medium text-slate-100">
						{word}
					</span>
				</div>
			{/each}
		</div>

		{#if !revealed}
			<div
				class="absolute inset-0 flex flex-col items-center justify-center rounded-2xl bg-black/35 p-4 text-center"
			>
				<p class="mb-3 max-w-xs text-xs text-slate-300">
					Make sure no one can see your screen or record screenshots before revealing.
				</p>
				<Button variant="secondary" size="sm" onclick={() => (revealed = true)}>
					<Eye class="h-4 w-4" />
					Reveal Recovery Phrase
				</Button>
			</div>
		{/if}
	</div>

	<div class="flex flex-wrap items-center justify-between gap-2">
		<Button variant="ghost" size="sm" onclick={() => (revealed = !revealed)}>
			{#if revealed}
				<EyeOff class="h-4 w-4" />
				Hide words
			{:else}
				<Eye class="h-4 w-4" />
				Show words
			{/if}
		</Button>

		{#if allowCopy}
			<Button variant="outline" size="sm" onclick={() => void copyPhrase()}>
				{#if copied}
					<Check class="h-4 w-4 text-emerald-400" />
					Copied (clear clipboard after saving)
				{:else}
					<Copy class="h-4 w-4" />
					Copy phrase
				{/if}
			</Button>
		{/if}
	</div>
</div>
