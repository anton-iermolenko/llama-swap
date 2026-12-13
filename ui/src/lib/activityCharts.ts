import type { ActivityPoint, HistogramData } from "./types";

export type ChartMetric = "prefill" | "decode" | "acceptance";
export interface MetricPoint extends ActivityPoint { value: number; opacity: number }
export interface ChartRange { min: number; max: number; includeMax: boolean }

export function metricPoints(points: ActivityPoint[], metric: ChartMetric, model = ""): MetricPoint[] {
  const ordered = points.filter(p => (!model || p.model === model) && Number.isFinite(p[metric]) &&
    (metric === "acceptance" ? p[metric] >= 0 && p[metric] <= 100 : p[metric] > 0))
    .sort((a, b) => a.id - b.id);
  return ordered.map((p, i) => ({ ...p, value: p[metric],
    opacity: ordered.length === 1 ? 1 : Math.min(1, 0.12 + 0.98 * i / (ordered.length - 1)) }));
}

export function histogram(points: MetricPoint[]): HistogramData | null {
  if (!points.length) return null;
  const values = points.map(p => p.value).sort((a, b) => a - b);
  const min = values[0], max = values[values.length - 1];
  const bins = new Array<number>(min === max ? 1 : Math.min(20, Math.max(5, Math.ceil(Math.log2(values.length)) + 1))).fill(0);
  const binSize = (max - min) / bins.length;
  for (const value of values) {
    let index = binSize === 0 ? 0 : Math.min(bins.length - 1, Math.floor((value - min) / binSize));
    // Use the same bounds as the drill-down when floating-point division
    // rounds a boundary value into a neighboring bucket.
    while (index > 0 && value < min + index * binSize) index--;
    while (index < bins.length - 1 && value >= min + (index + 1) * binSize) index++;
    bins[index]++;
  }
  const percentile = (p: number) => {
    const i = (values.length - 1) * p;
    return values[Math.floor(i)] + (values[Math.ceil(i)] - values[Math.floor(i)]) * (i % 1);
  };
  return { bins, min, max, binSize, p50: percentile(.5), p95: percentile(.95), p99: percentile(.99) };
}

export function binRange(data: HistogramData, index: number): ChartRange {
  return { min: data.min + index * data.binSize,
    max: index === data.bins.length - 1 ? data.max : data.min + (index + 1) * data.binSize,
    includeMax: index === data.bins.length - 1 };
}

export function inRange(value: number, range: ChartRange): boolean {
  return value >= range.min && (range.includeMax ? value <= range.max : value < range.max);
}

export interface PositionedPoint { point: MetricPoint; x: number; y: number }

// Pack similar values into vertical lanes. X always retains the exact value;
// the lanes have no numeric meaning and never average or discard operations.
export function scatterLayout(points: MetricPoint[], range: ChartRange, width: number, height: number, tolerance = 6): PositionedPoint[] {
  const padding = 28, usable = Math.max(1, width - 2 * padding);
  const span = range.max - range.min;
  const lanes = Math.max(1, Math.floor((height - 64) / 7));
  const groups = new Map<number, number>();
  return points.map(point => {
    const key = Math.round(point.value / (2 * tolerance));
    const count = groups.get(key) ?? 0;
    groups.set(key, count + 1);
    const lane = count % lanes;
    const offset = lane === 0 ? 0 : Math.ceil(lane / 2) * (lane % 2 ? 1 : -1);
    return { point, x: padding + (span > 0 ? (point.value - range.min) / span : .5) * usable,
      y: (height - 40) / 2 + offset * 7 };
  });
}

export function nearestPoint(points: PositionedPoint[], x: number, y: number): PositionedPoint | null {
  let result: PositionedPoint | null = null, distance = 100;
  // Later (newer) points win when dense dots share the same position.
  for (const p of points) {
    const d = (p.x - x) ** 2 + (p.y - y) ** 2;
    if (d <= distance) { distance = d; result = p; }
  }
  return result;
}
