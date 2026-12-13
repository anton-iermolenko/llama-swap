<script lang="ts">
  import type { MetricPoint, ChartRange } from "../lib/activityCharts";
  import { histogram, binRange, inRange } from "../lib/activityCharts";
  import TokenHistogram from "./TokenHistogram.svelte";
  import MetricScatter from "./MetricScatter.svelte";
  import { Button } from "$lib/components/ui/button/index.js";
  import { ArrowLeft } from "@lucide/svelte";

  let { points, title, unit, color, colorClass, tolerance = 6 }: {
    points: MetricPoint[]; title: string; unit: string; color: string; colorClass: string; tolerance?: number;
  } = $props();
  let selected = $state<ChartRange | null>(null);
  const data = $derived(histogram(points));
  const visible = $derived(selected ? points.filter(p => inRange(p.value, selected!)) : points);
</script>

<div class="min-w-0">
  <div class="text-muted-foreground mb-1 flex min-h-7 items-center gap-2 text-sm font-medium">
    {#if selected}<Button variant="ghost" size="xs" onclick={() => { selected = null; }} aria-label="Back to {title} histogram"><ArrowLeft /> Back</Button>{/if}
    <span>{title}</span>
  </div>
  {#if selected}
    <div class="mb-1 text-xs text-muted-foreground">{selected.min.toFixed(2)}–{selected.max.toFixed(2)} {unit}</div>
    <MetricScatter points={visible} range={selected} {unit} {color} {tolerance} />
  {:else if data}
    <TokenHistogram {data} {unit} {colorClass} onBinClick={index => { selected = binRange(data!, index); }} />
  {:else}
    <div class="text-muted-foreground py-6 text-center text-sm">No {title.toLowerCase()} data yet</div>
  {/if}
</div>
