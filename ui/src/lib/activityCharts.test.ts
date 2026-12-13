import { describe, expect, it } from "vitest";
import type { ActivityPoint } from "./types";
import { metricPoints, histogram, binRange, inRange, scatterLayout, nearestPoint } from "./activityCharts";

function point(id: number, prefill: number, model = "ninfer"): ActivityPoint {
  return { id, prefill, model, timestamp: "2026-12-13T12:00:00Z", decode: prefill / 10, acceptance: 60 };
}

describe("activity histogram drill-down", () => {
  it("filters models and invalid metrics, with older dots fading and newest dots opaque", () => {
    const input = [point(3, 110), point(1, 100), point(2, 120, "qengine"), point(4, -1)];
    const points = metricPoints(input, "prefill", "ninfer");
    expect(points.map(p => p.id)).toEqual([1, 3]);
    expect(points[0].opacity).toBeCloseTo(.12);
    expect(points[1].opacity).toBe(1);
    expect(input[0].id).toBe(3);
    expect(metricPoints([point(1, 100)], "prefill")[0].opacity).toBe(1);
    expect(metricPoints([{ ...point(1, 0), acceptance: 0 }, { ...point(2, 0), acceptance: 101 }], "acceptance").map(p => p.value)).toEqual([0]);
  });

  it("each bar reveals exactly its operations, including the maximum only in the last bin", () => {
    const points = metricPoints(Array.from({ length: 5000 }, (_, i) => point(i + 1, 100 + (i % 1000) / 10)), "prefill");
    const data = histogram(points)!;
    const ids = new Set<number>();
    data.bins.forEach((count, index) => {
      const selected = points.filter(p => inRange(p.value, binRange(data, index)));
      expect(selected).toHaveLength(count);
      selected.forEach(p => { expect(ids.has(p.id)).toBe(false); ids.add(p.id); });
    });
    expect(ids.size).toBe(5000);
    expect(histogram([])).toBeNull();
  });

  it("packs 5000 dots without losing exact values or mapping recency to a coordinate", () => {
    const points = metricPoints(Array.from({ length: 5000 }, (_, i) => point(i + 1, 234 + (i % 120) / 10)), "prefill");
    const range = { min: 230, max: 250, includeMax: true };
    const layout = scatterLayout(points, range, 600, 220);
    expect(layout).toHaveLength(5000);
    expect(layout.every(p => Number.isFinite(p.x) && Number.isFinite(p.y) && p.x >= 28 && p.x <= 572 && p.y > 0 && p.y < 185)).toBe(true);
    expect(layout[0].point.value).toBe(234);
    expect(layout[0].x).toBeCloseTo(28 + 4 / 20 * 544);
    const last = layout[layout.length - 1];
    expect(nearestPoint(layout, last.x, last.y)?.point.id).toBe(last.point.id);
    expect(nearestPoint(layout, -100, -100)).toBeNull();
  });

  it("keeps floating-point boundary values in the same bar and drill-down", () => {
    const points = metricPoints([point(1, .2), point(2, .5), point(3, .7000000000000001)], "prefill");
    const data = histogram(points)!;
    data.bins.forEach((count, i) => expect(points.filter(p => inRange(p.value, binRange(data, i)))).toHaveLength(count));
  });

  it("keeps identical values centered and individually inspectable", () => {
    const points = metricPoints([point(1, 100), point(2, 100)], "prefill");
    const data = histogram(points)!;
    expect(data.bins).toEqual([2]);
    const range = binRange(data, 0);
    const layout = scatterLayout(points, range, 600, 220);
    expect(layout.map(p => p.x)).toEqual([300, 300]);
    expect(layout[0].y).not.toBe(layout[1].y);
    expect(points.filter(p => inRange(p.value, range))).toHaveLength(2);
  });
});
