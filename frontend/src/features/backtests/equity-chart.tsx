import type { BacktestReport } from "@/api/generated/types.gen"
import { TimeChart } from "@/components/time-chart"
import { formatPercent, formatUsd } from "@/features/bots/format"
import { formatUtcDay } from "@/features/portfolio/values"

export type Range = [low: number, high: number]

export const equityRange = (reports: BacktestReport[]): Range => {
  const values = reports.flatMap(({ curve }) => curve.map(({ equityUsd }) => Number(equityUsd)))
  return [Math.min(...values), Math.max(...values)]
}

export function EquityChart({ label, report, capitalUsd, range }: { label: string; report: BacktestReport; capitalUsd: string; range?: Range }) {
  const points = report.curve.map(({ at, equityUsd, drawdown }) => ({
    time: Date.parse(at), value: Number(equityUsd), detail: drawdown === 0 ? "Al punto più alto" : `${formatPercent(drawdown, 2)} sotto il punto più alto`,
  }))
  return (
    <div className="rounded-xl bg-card p-4 ring-1 ring-foreground/10">
      <TimeChart label={label} points={points} baseline={Number(capitalUsd)} range={range} formatValue={(value) => formatUsd(String(value))} formatTime={formatUtcDay} />
    </div>
  )
}
