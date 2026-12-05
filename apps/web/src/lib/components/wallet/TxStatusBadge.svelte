<script lang="ts">
	import Badge from '#lib/components/ui/Badge.svelte';
	import type { TxSummaryDto } from '#lib/api/schemas.ts';

	interface Props {
		status: TxSummaryDto['status'];
		confirmations: number;
	}

	let { status, confirmations }: Props = $props();

	const badgeConfig = $derived.by(() => {
		switch (status) {
			case 'confirmed':
				return { variant: 'success' as const, label: `Confirmed (${confirmations})` };
			case 'confirming':
				return { variant: 'warning' as const, label: `Confirming (${confirmations}/6)` };
			case 'pending':
				return { variant: 'warning' as const, label: 'Pending (Mempool)' };
			case 'reorged':
				return { variant: 'destructive' as const, label: 'Reorged' };
			case 'failed':
				return { variant: 'destructive' as const, label: 'Failed' };
		}
	});
</script>

<Badge variant={badgeConfig.variant}>{badgeConfig.label}</Badge>
