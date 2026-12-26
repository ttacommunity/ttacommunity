/** A chart with a line for each player compared, told apart by colour and by the shape of its marks; a legend entry hides or shows its line. */
import { CategoryScale, Chart, Legend, LinearScale, LineController, LineElement, PointElement, Tooltip } from 'chart.js';
import { useEffect, useRef } from 'react';
import { chartTheme, documentTokens } from '../lib/chart-theme';
import type { ChartLine, ChartPoint } from '../lib/compare-charts';
import './CompareChart.css';

Chart.register(CategoryScale, Legend, LinearScale, LineController, LineElement, PointElement, Tooltip);

const SHAPES = ['circle', 'rect', 'triangle', 'rectRot', 'star', 'rectRounded', 'crossRot', 'cross'] as const;

interface Props {
  /** What the chart shows, for a screen reader, which gets the same figures from the page's table. */
  label: string;
  lines: readonly ChartLine[];
  slots: Readonly<Record<string, number>>;
  /** What the height is, beside the axis. */
  axis: string;
  /** The best is the lowest number, drawn at the top. */
  reversed?: boolean;
  /** Only whole numbers mark the height. */
  whole?: boolean;
  min?: number;
  max?: number;
  /** The marks along the bottom and what each is called. */
  ticks: readonly { value: number; label: string }[];
  /** A tooltip's first line, for a place along the bottom. */
  titleOf: (point: ChartPoint) => string;
  /** A tooltip's line for a player's mark. */
  textOf: (point: ChartPoint) => string;
}

export default function CompareChart({ label, lines, slots, axis, reversed = false, whole = false, min, max, ticks, titleOf, textOf }: Props) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const hidden = useRef(new Set<string>());
  useEffect(() => {
    if (canvas.current === null) return;
    const theme = chartTheme(documentTokens);
    const narrow = canvas.current.clientWidth < 500;
    const names = new Map(ticks.map((t) => [t.value, t.label]));
    const chart = new Chart(canvas.current, {
      type: 'line',
      data: {
        datasets: lines.map(({ name, points }) => {
          const slot = slots[name] ?? 0;
          const colour = documentTokens(`--compared-${slot + 1}`);
          const few = points.length <= 60;
          return {
            label: name,
            data: points as ChartPoint[],
            hidden: hidden.current.has(name),
            borderColor: colour,
            backgroundColor: colour,
            borderWidth: 2,
            pointStyle: SHAPES[slot % SHAPES.length],
            pointRadius: points.map((p) => (p.medal ? 7 : few ? 4 : 2) * (narrow ? 0.7 : 1)),
            clip: 10,
            pointHoverRadius: 8,
          };
        }),
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        animation: false,
        parsing: false,
        interaction: { mode: 'nearest', axis: 'x', intersect: false },
        plugins: {
          legend: {
            labels: { ...theme.legend, usePointStyle: true },
            onClick: (_, item, legend) => {
              const index = item.datasetIndex ?? 0;
              const show = !legend.chart.isDatasetVisible(index);
              legend.chart.setDatasetVisibility(index, show);
              if (show) hidden.current.delete(item.text);
              else hidden.current.add(item.text);
              legend.chart.update();
            },
          },
          tooltip: {
            ...theme.tooltip,
            usePointStyle: true,
            callbacks: {
              title: (items) => (items.length === 0 ? '' : titleOf(items[0].raw as ChartPoint)),
              label: (item) => ` ${item.dataset.label}: ${textOf(item.raw as ChartPoint)}`,
            },
          },
        },
        scales: {
          x: {
            type: 'linear',
            bounds: 'data',
            min: ticks.length === 1 ? ticks[0].value - 1 : undefined,
            max: ticks.length === 1 ? ticks[0].value + 1 : undefined,
            grid: { ...theme.grid, drawTicks: false },
            afterBuildTicks: (scale) => {
              scale.ticks = ticks.map(({ value }) => ({ value }));
            },
            ticks: { ...theme.ticks, autoSkip: true, maxRotation: 0, padding: 6, callback: (value) => names.get(Number(value)) ?? '' },
          },
          y: {
            reverse: reversed,
            min,
            max,
            title: theme.axisTitle(axis),
            grid: theme.grid,
            ticks: { ...theme.ticks, ...(whole ? { precision: 0 } : {}) },
          },
        },
      },
    });
    return () => chart.destroy();
  }, [lines, slots, axis, reversed, whole, min, max, ticks, titleOf, textOf]);
  return (
    <div className="compare-chart" role="img" aria-label={label}>
      <canvas ref={canvas} />
    </div>
  );
}
