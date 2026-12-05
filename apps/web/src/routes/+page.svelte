<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';

	$effect(() => {
		if (!walletStore.initialized) return;
		if (!walletStore.hasAnyVault) {
			void goto(resolve('/onboarding'), { replaceState: true });
		} else if (!walletStore.isUnlocked) {
			void goto(resolve('/unlock'), { replaceState: true });
		} else {
			void goto(resolve('/dashboard'), { replaceState: true });
		}
	});
</script>

<div class="flex min-h-screen items-center justify-center bg-[#0b0d12] text-sm text-slate-400">
	Loading SatsVault...
</div>
