<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Dialog } from 'bits-ui';
	import { X } from '@lucide/svelte';
	import { cn } from '#lib/utils.ts';

	interface Props {
		open?: boolean;
		title: string;
		description?: string;
		class?: string;
		children: Snippet;
	}

	let {
		open = $bindable(false),
		title,
		description = '',
		class: className = '',
		children
	}: Props = $props();
</script>

<Dialog.Root bind:open>
	<Dialog.Portal>
		<Dialog.Overlay class="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm transition-opacity" />
		<Dialog.Content
			class={cn(
				'fixed top-1/2 left-1/2 z-50 w-[min(92vw,30rem)] -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-white/10 bg-[#141926] p-6 text-slate-100 shadow-2xl shadow-black/60 focus:outline-none',
				className
			)}
		>
			<div class="mb-4 flex items-start justify-between gap-4">
				<div>
					<Dialog.Title class="text-base font-semibold text-white">{title}</Dialog.Title>
					{#if description}
						<Dialog.Description class="mt-1 text-xs text-slate-400">
							{description}
						</Dialog.Description>
					{/if}
				</div>
				<Dialog.Close
					class="rounded-lg p-1.5 text-slate-400 transition-colors hover:bg-white/8 hover:text-white"
					aria-label="Close dialog"
				>
					<X class="h-4 w-4" />
				</Dialog.Close>
			</div>
			{@render children()}
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
