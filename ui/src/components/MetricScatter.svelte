<script lang="ts">
  import { onMount } from "svelte";
  import { scatterLayout, nearestPoint, type MetricPoint, type ChartRange } from "../lib/activityCharts";

  let { points, range, unit, color, tolerance = 6 }: {
    points: MetricPoint[]; range: ChartRange; unit: string; color: string; tolerance?: number;
  } = $props();
  let canvas = $state<HTMLCanvasElement>();
  let width = $state(600), themeVersion = $state(0);
  const height = 220;
  let hoveredID = $state<number | null>(null);
  const positions = $derived(scatterLayout(points, range, width, height, tolerance));
  const hovered = $derived(positions.find(p => p.point.id === hoveredID) ?? null);
  const average = $derived(points.length ? points.reduce((sum, p) => sum + p.value, 0) / points.length : 0);

  onMount(() => {
    const resize = new ResizeObserver(([entry]) => { width = entry.contentRect.width; });
    resize.observe(canvas!);
    const theme = new MutationObserver(() => { themeVersion++; });
    theme.observe(document.documentElement, { attributes: true, attributeFilter: ["class", "style"] });
    return () => { resize.disconnect(); theme.disconnect(); };
  });

  $effect(() => {
    themeVersion;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const dpr = window.devicePixelRatio || 1;
    canvas.width = Math.round(width * dpr);
    canvas.height = height * dpr;
    ctx.scale(dpr, dpr);
    const foreground = getComputedStyle(canvas).color;
    ctx.strokeStyle = foreground;
    ctx.globalAlpha = .25;
    ctx.beginPath(); ctx.moveTo(28, height - 35); ctx.lineTo(width - 28, height - 35); ctx.stroke();
    ctx.globalAlpha = .7;
    ctx.fillStyle = foreground;
    ctx.font = "12px system-ui";
    const ticks = range.min === range.max ? 1 : width < 400 ? 3 : 5;
    for (let i = 0; i < ticks; i++) {
      const fraction = ticks === 1 ? .5 : i / (ticks - 1);
      const value = range.min + (range.max - range.min) * fraction;
      const x = 28 + (width - 56) * fraction;
      ctx.textAlign = ticks === 1 ? "center" : i === 0 ? "left" : i === ticks - 1 ? "right" : "center";
      ctx.fillText(value.toLocaleString(undefined, { maximumFractionDigits: 2 }), x, height - 14);
    }
    ctx.fillStyle = color;
    for (const p of positions) {
      ctx.globalAlpha = p.point.opacity;
      ctx.beginPath(); ctx.arc(p.x, p.y, 2.8, 0, Math.PI * 2); ctx.fill();
    }
    if (hovered) {
      ctx.globalAlpha = 1; ctx.strokeStyle = foreground;
      ctx.beginPath(); ctx.arc(hovered.x, hovered.y, 5, 0, Math.PI * 2); ctx.stroke();
    }
    ctx.globalAlpha = 1;
  });

  function move(event: PointerEvent) {
    const bounds = canvas!.getBoundingClientRect();
    hoveredID = nearestPoint(positions, event.clientX - bounds.left, event.clientY - bounds.top)?.point.id ?? null;
  }
  function navigate(event: KeyboardEvent) {
    if (event.key === "Escape") { hoveredID = null; return; }
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key) || !positions.length) return;
    event.preventDefault();
    const index = positions.findIndex(p => p.point.id === hovered?.point.id);
    const next = event.key === "Home" ? 0 : event.key === "End" ? positions.length - 1 :
      (index + (event.key === "ArrowLeft" ? -1 : 1) + positions.length) % positions.length;
    hoveredID = positions[next].point.id;
  }
</script>

<div class="relative" data-testid="metric-scatter">
  <canvas bind:this={canvas} style="width: 100%; height: {height}px" class="block rounded outline-none focus-visible:ring-2 focus-visible:ring-ring"
    tabindex="0" aria-label="{points.length} operations, {unit}. Use left and right arrow keys to inspect individual operations."
    onpointermove={move} onpointerleave={() => { hoveredID = null; }} onkeydown={navigate}
    onfocus={() => { hoveredID = positions[positions.length - 1]?.point.id ?? null; }} onblur={() => { hoveredID = null; }}>
    {points.length} operations. Average {average.toFixed(2)} {unit}.
  </canvas>
  {#if hovered}
    <div class="pointer-events-none absolute right-2 top-1 z-10 max-w-[90%] rounded-md border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-md" role="status">
      <div class="font-semibold">{hovered.point.value} {unit}</div>
      <div>#{hovered.point.id} · {hovered.point.model}</div>
      <div class="text-muted-foreground">{new Date(hovered.point.timestamp).toLocaleString()}</div>
    </div>
  {/if}
  <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
    <span>{points.length.toLocaleString()} operations · Average {average.toFixed(2)} {unit}</span>
    <span class="inline-flex items-center gap-2">Older <span class="h-2 w-16 rounded" style="background: linear-gradient(to right, {color}20, {color})"></span> Newer</span>
  </div>
</div>
