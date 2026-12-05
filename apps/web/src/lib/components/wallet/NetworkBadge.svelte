<script lang="ts">
	import { resolve } from '$app/paths';
	import Badge from '#lib/components/ui/Badge.svelte';
	import { getNetworkConfig, type BitcoinNetwork } from '#lib/bitcoin/networks.ts';

	interface Props {
		network: BitcoinNetwork;
		href?: '/settings/network' | '/unlock' | '/onboarding' | '/onboarding/ready';
	}

	let { network, href = '/settings/network' }: Props = $props();

	const cfg = $derived(getNetworkConfig(network));
	const dotClass = $derived(
		network === 'regtest' ? 'bg-emerald-400' : network === 'signet' ? 'bg-sky-400' : 'bg-orange-400'
	);
</script>

<a href={resolve(href)} class="inline-flex items-center focus:outline-none">
	<Badge variant={network} class="cursor-pointer transition-opacity hover:opacity-90">
		<span class={`h-1.5 w-1.5 rounded-full ${dotClass}`}></span>
		{cfg.label}
	</Badge>
</a>
