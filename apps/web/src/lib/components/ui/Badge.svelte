<script lang="ts">
	import type { Snippet } from 'svelte';
	import { tv, type VariantProps } from 'tailwind-variants';
	import { cn } from '#lib/utils.ts';

	const badgeVariants = tv({
		base: 'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium tracking-tight',
		variants: {
			variant: {
				default: 'border-white/10 bg-white/6 text-slate-200',
				success: 'border-emerald-500/30 bg-emerald-500/12 text-emerald-300',
				warning: 'border-amber-500/30 bg-amber-500/12 text-amber-300',
				destructive: 'border-red-500/30 bg-red-500/12 text-red-300',
				regtest: 'border-emerald-500/35 bg-emerald-500/12 text-emerald-300',
				signet: 'border-sky-500/35 bg-sky-500/12 text-sky-300',
				mainnet: 'border-orange-500/40 bg-orange-500/15 text-orange-300'
			}
		},
		defaultVariants: {
			variant: 'default'
		}
	});

	type BadgeVariants = VariantProps<typeof badgeVariants>;

	interface Props {
		variant?: BadgeVariants['variant'];
		class?: string;
		children: Snippet;
	}

	let { variant = 'default', class: className = '', children }: Props = $props();
</script>

<span class={cn(badgeVariants({ variant }), className)}>
	{@render children()}
</span>
