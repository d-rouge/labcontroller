import { useCallback, useState, type KeyboardEvent, type PointerEvent } from "react"

export type TimePoint = { time: number; value: number; detail?: string }

type Props = {
  /** What the line shows. It names the chart for screen readers. */
  label: string
  /** In order of time, at least one. */
  points: TimePoint[]
  formatValue: (value: number) => string
  formatTime: (time: number) => string
  /** Limits of the time axis. By default the first and the last point. */
  start?: number
  end?: number
  /** Reference value, such as zero or the starting capital. The area reaches it and the scale always shows it. */
  baseline?: number
  /** Values that the scale must also cover, so that several charts can share one. */
  range?: [low: number, high: number]
  /** Holds each value until the next point. The line then starts from the baseline. */
  step?: boolean
}

const height = 260
const margin = { top: 12, right: 12, bottom: 28 }

/** Up to about five round values that cover the range from low to high. */
export function scaleTicks(low: number, high: number): number[] {
  const span = high - low || Math.abs(high) || 1
  const magnitude = 10 ** Math.floor(Math.log10(span / 4))
  const size = [1, 2, 2.5, 5, 10].map((factor) => factor * magnitude).find((value) => span / value <= 4) ?? span
  const first = Math.floor(low / size)
  const last = Math.max(Math.ceil(high / size), first + 1)
  // Multiplying whole numbers avoids the error that repeated additions would build up.
  return Array.from({ length: last - first + 1 }, (_, index) => Number(((first + index) * size).toPrecision(12)))
}

function useWidth() {
  const [width, setWidth] = useState(0)
  const ref = useCallback((element: HTMLElement | null) => {
    if (!element) return
    const observer = new ResizeObserver(([entry]) => { if (entry) setWidth(entry.contentRect.width) })
    observer.observe(element)
    return () => { observer.disconnect() }
  }, [])
  return [ref, width] as const
}

/** A line over time for one series. The page that uses it also lists the values in a table. */
export function TimeChart({ label, points, formatValue, formatTime, start, end, baseline = 0, range = [baseline, baseline], step = false }: Props) {
  const [ref, width] = useWidth()
  const [selected, setSelected] = useState<number>()
  const [visible, setVisible] = useState(false)
  const last = points.length - 1
  const index = Math.min(selected ?? last, last)
  const active = points[index]
  if (!active) return null

  const from = start ?? points[0]?.time ?? 0
  const to = Math.max(end ?? points[last]?.time ?? 0, from + 1)
  const values = points.map(({ value }) => value)
  const ticks = scaleTicks(Math.min(baseline, ...range, ...values), Math.max(baseline, ...range, ...values))
  const low = ticks[0] ?? 0
  const high = ticks[ticks.length - 1] ?? 1
  const left = Math.max(...ticks.map((tick) => formatValue(tick).length)) * 7 + 12
  const plot = Math.max(width - left - margin.right, 1)
  const x = (time: number) => left + ((time - from) / (to - from)) * plot
  const y = (value: number) => margin.top + ((high - value) / (high - low)) * (height - margin.top - margin.bottom)

  const line = step
    ? `M${x(from)},${y(baseline)}${points.map(({ time, value }) => `H${x(time)}V${y(value)}`).join("")}H${x(to)}`
    : `M${points.map(({ time, value }) => `${x(time)},${y(value)}`).join("L")}`
  const areaStart = step ? from : points[0]?.time ?? from
  const areaEnd = step ? to : points[last]?.time ?? to
  const timeTicks = plot > 420 ? [0, 1 / 3, 2 / 3, 1] : [0, 1]

  function hide() {
    setSelected(undefined)
    setVisible(false)
  }

  function follow(event: PointerEvent<HTMLElement>) {
    const position = event.clientX - event.currentTarget.getBoundingClientRect().left
    let nearest = 0
    points.forEach(({ time }, candidate) => {
      if (Math.abs(x(time) - position) < Math.abs(x(points[nearest]?.time ?? 0) - position)) nearest = candidate
    })
    setSelected(nearest)
    setVisible(true)
  }

  function move(event: KeyboardEvent) {
    const target = { ArrowLeft: index - 1, ArrowDown: index - 1, ArrowRight: index + 1, ArrowUp: index + 1, Home: 0, End: last }[event.key]
    if (target === undefined) return
    event.preventDefault()
    setSelected(Math.max(0, Math.min(last, target)))
    setVisible(true)
  }

  const description = `${formatTime(active.time)}: ${formatValue(active.value)}${active.detail ? `, ${active.detail}` : ""}`
  return (
    <div ref={ref} role="slider" tabIndex={0} aria-label={label} aria-orientation="horizontal"
      aria-valuemin={1} aria-valuemax={points.length} aria-valuenow={index + 1} aria-valuetext={description}
      onPointerMove={follow} onPointerDown={follow} onPointerLeave={hide}
      onFocus={() => setVisible(true)} onBlur={hide} onKeyDown={move}
      className="relative touch-pan-y rounded-lg outline-none focus-visible:ring-3 focus-visible:ring-ring"
      style={{ height }}>
      {width > 0 && (
        <>
          <svg aria-hidden="true" width={width} height={height} className="absolute inset-0 text-xs tabular-nums">
            {ticks.map((tick) => (
              <g key={tick}>
                <line x1={left} x2={width - margin.right} y1={y(tick)} y2={y(tick)} className="stroke-border" />
                <text x={left - 10} y={y(tick)} dy="0.32em" textAnchor="end" className="fill-muted-foreground">{formatValue(tick)}</text>
              </g>
            ))}
            {timeTicks.map((share) => (
              <text key={share} x={left + share * plot} y={height - 6} className="fill-muted-foreground"
                textAnchor={share === 0 ? "start" : share === 1 ? "end" : "middle"}>
                {formatTime(from + share * (to - from))}
              </text>
            ))}
            <path d={`${step ? line : `M${x(areaStart)},${y(baseline)}L${line.slice(1)}`}L${x(areaEnd)},${y(baseline)}Z`} className="fill-chart/10" />
            <line x1={left} x2={width - margin.right} y1={y(baseline)} y2={y(baseline)} className="stroke-muted-foreground" />
            <path d={line} fill="none" strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" className="stroke-chart" />
            {visible && <line x1={x(active.time)} x2={x(active.time)} y1={margin.top} y2={height - margin.bottom} className="stroke-foreground/50" />}
            <circle cx={x(active.time)} cy={y(active.value)} r={5} strokeWidth={2} className="fill-chart stroke-card" />
          </svg>
          {visible && (
            <div aria-hidden="true"
              className="pointer-events-none absolute top-0 z-10 w-max max-w-52 rounded-lg bg-card px-3 py-2 text-xs shadow-md ring-1 ring-foreground/10"
              style={x(active.time) > left + plot / 2 ? { right: width - x(active.time) + 12 } : { left: x(active.time) + 12 }}>
              <p className="text-sm font-semibold tabular-nums">{formatValue(active.value)}</p>
              <p className="text-muted-foreground">{formatTime(active.time)}</p>
              {active.detail && <p className="text-muted-foreground">{active.detail}</p>}
            </div>
          )}
        </>
      )}
    </div>
  )
}
