<script lang="ts">
	import type { HTMLButtonAttributes } from 'svelte/elements';
	import type { Snippet } from 'svelte';
	import { tv, type VariantProps } from 'tailwind-variants';
	import { cn } from '#lib/utils.ts';

	const buttonVariants = tv({
		base: 'inline-flex items-center justify-center gap-2 rounded-xl font-medium transition-all duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-400/70 disabled:pointer-events-none disabled:opacity-45 cursor-pointer select-none',
		variants: {
			variant: {
				default:
					'bg-amber-500 text-slate-950 hover:bg-amber-400 active:scale-[0.99] shadow-sm shadow-amber-500/15',
				secondary:
					'bg-[#1c2231] text-slate-100 hover:bg-[#242c3f] border border-white/10 active:scale-[0.99]',
				outline:
					'border border-white/12 bg-transparent text-slate-200 hover:bg-white/5 hover:border-white/20',
				ghost: 'bg-transparent text-slate-300 hover:bg-white/6 hover:text-white',
				destructive:
					'bg-red-500/90 text-white hover:bg-red-500 border border-red-400/30 active:scale-[0.99]'
			},
			size: {
				sm: 'h-8 px-3 text-xs',
				md: 'h-10 px-4 text-sm',
				lg: 'h-12 px-5 text-sm font-semibold',
				icon: 'h-9 w-9 p-0'
			}
		},
		defaultVariants: {
			variant: 'default',
			size: 'md'
		}
	});

	type ButtonVariants = VariantProps<typeof buttonVariants>;

	interface Props extends HTMLButtonAttributes {
		variant?: ButtonVariants['variant'];
		size?: ButtonVariants['size'];
		class?: string;
		children: Snippet;
	}

	let {
		variant = 'default',
		size = 'md',
		type = 'button',
		class: className = '',
		children,
		...rest
	}: Props = $props();
</script>

<button {type} class={cn(buttonVariants({ variant, size }), className)} {...rest}>
	{@render children()}
</button>
