<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { cn } from '#lib/utils.ts';

	interface Props extends Omit<HTMLInputAttributes, 'value'> {
		value?: string;
		class?: string;
	}

	let { value = $bindable(), type = 'text', class: className = '', ...rest }: Props = $props();
</script>

<input
	{type}
	bind:value
	class={cn(
		'flex h-11 w-full rounded-xl border border-white/10 bg-[#0d1018] px-3.5 py-2 text-sm text-slate-100 transition-colors placeholder:text-slate-500 focus-visible:border-amber-400/70 focus-visible:ring-2 focus-visible:ring-amber-400/25 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50',
		className
	)}
	{...rest}
/>
