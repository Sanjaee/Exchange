<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.ts';

	interface Props {
		class?: string;
		children: Snippet;
	}

	let { class: className = '', children }: Props = $props();
</script>

<div
	class={cn(
		'rounded-2xl border border-white/8 bg-[#121621] p-5 shadow-lg shadow-black/25',
		className
	)}
>
	{@render children()}
</div>
