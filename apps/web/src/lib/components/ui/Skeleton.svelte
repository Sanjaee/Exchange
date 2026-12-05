<script lang="ts">
	import { cn } from '#lib/utils.ts';

	interface Props {
		class?: string;
	}

	let { class: className = 'h-5 w-24' }: Props = $props();
</script>

<div class={cn('animate-pulse rounded-lg bg-white/8', className)}></div>
