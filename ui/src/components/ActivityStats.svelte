<script lang="ts">
  import type { ActivityStatsData } from "../lib/types";
  import { persistentStore } from "../stores/persistent";
  import ActivityMetricChart from "./ActivityMetricChart.svelte";
  import { metricPoints } from "../lib/activityCharts";
  import { ChevronDown, X } from "@lucide/svelte";
  import * as Card from "$lib/components/ui/card/index.js";
  import { Button } from "$lib/components/ui/button/index.js";

  interface Props {
    stats: ActivityStatsData | null;
  }

  let { stats }: Props = $props();

  const nf = new Intl.NumberFormat();
  // smaller screens get larger units (e.g. 309.7M) so the numbers don't collide
  const compact = new Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 });
  const items = $derived([
    { label: "Requests", value: stats?.total_requests ?? 0, unit: "completed" },
    { label: "Cached", value: stats?.total_cache_tokens ?? 0, unit: "tokens" },
    { label: "Processed", value: stats?.total_input_tokens ?? 0, unit: "tokens" },
    { label: "Generated", value: stats?.total_output_tokens ?? 0, unit: "tokens" },
  ]);
  const histogramCollapsed = persistentStore<boolean>("activity-histogram-collapsed", false);
  let selectedModel = $state("");
  const recent = $derived(stats?.recent ?? []);
  const models = $derived([...new Set(recent.map(p => p.model))].sort());
  const activeModel = $derived(models.includes(selectedModel) ? selectedModel : "");
  const prompt = $derived(metricPoints(recent, "prefill", activeModel));
  const generation = $derived(metricPoints(recent, "decode", activeModel));
  const acceptance = $derived(metricPoints(recent, "acceptance", activeModel));
</script>

<Card.Root class="relative p-3">
  <Button
    variant="ghost"
    size="icon-xs"
    class="text-muted-foreground absolute right-2 top-2 rounded-full"
    onclick={() => ($histogramCollapsed = !$histogramCollapsed)}
    title={$histogramCollapsed ? "Show histograms" : "Hide histograms"}
  >
    {#if $histogramCollapsed}
      <ChevronDown />
    {:else}
      <X />
    {/if}
  </Button>
  {#if !$histogramCollapsed}
    <div class="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2 pr-8">
      <label class="inline-flex items-center gap-2 text-xs text-muted-foreground">
        Chart model
        <select class="max-w-64 rounded-md border bg-background px-2 py-1 text-sm text-foreground" bind:value={selectedModel}>
          <option value="">All models</option>
          {#each models as model}<option value={model}>{model}</option>{/each}
        </select>
      </label>
      <span class="text-xs text-muted-foreground">Latest {Math.min(recent.length, stats?.chart_window ?? 5000).toLocaleString()} chats · Click a bar to inspect points</span>
    </div>
    {#key activeModel}
    <div class="mb-3 grid gap-6 lg:grid-cols-2">
      <ActivityMetricChart points={prompt} title="Prompt Processing" unit="prompt tokens/sec" color="#f59e0b" colorClass="text-amber-500 dark:text-amber-400" />
      <ActivityMetricChart points={generation} title="Token Generation" unit="tokens/sec" color="#3b82f6" colorClass="text-blue-500 dark:text-blue-400" />
      <ActivityMetricChart points={acceptance} title="Draft/MTP acceptance" unit="% accepted" color="#10b981" colorClass="text-emerald-500 dark:text-emerald-400" tolerance={.5} />
    </div>
    {/key}
  {/if}
  <div class="grid grid-cols-2 gap-x-6 gap-y-3 text-sm sm:grid-cols-4">
    {#each items as item}
      <div class="min-w-0">
        <div class="text-muted-foreground text-xs uppercase tracking-wider">{item.label}</div>
        <div class="text-sm">
          <span class="font-semibold lg:hidden" title={nf.format(item.value)}>{compact.format(item.value)}</span>
          <span class="hidden font-semibold lg:inline">{nf.format(item.value)}</span>
          {item.unit}
        </div>
      </div>
    {/each}
  </div>
</Card.Root>
