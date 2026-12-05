<script lang="ts">
	import type { Snippet } from 'svelte';
	import { tv, type VariantProps } from 'tailwind-variants';
	import { cn } from '#lib/utils.ts';

	const alertVariants = tv({
		base: 'rounded-xl border px-4 py-3 text-sm leading-relaxed',
		variants: {
			variant: {
				info: 'border-sky-500/25 bg-sky-500/8 text-sky-200',
				warning: 'border-amber-500/30 bg-amber-500/10 text-amber-200',
				destructive: 'border-red-500/35 bg-red-500/10 text-red-200',
				success: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
			}
		},
		defaultVariants: {
			variant: 'info'
		}
	});

	type AlertVariants = VariantProps<typeof alertVariants>;

	interface Props {
		variant?: AlertVariants['variant'];
		class?: string;
		children: Snippet;
	}

	let { variant = 'info', class: className = '', children }: Props = $props();
</script>

<div role="alert" class={cn(alertVariants({ variant }), className)}>
	{@render children()}
</div>
