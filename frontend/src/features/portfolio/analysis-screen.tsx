import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import type { ReactNode } from "react"
import type { Analysis, AnalysisPeriod, AnalysisSlice } from "@/api/generated/types.gen"
import { zBotMode } from "@/api/generated/zod.gen"
import { FormField } from "@/components/form-field"
import { Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { TimeChart } from "@/components/time-chart"
import { NativeSelect } from "@/components/ui/native-select"
import { Facts } from "@/features/bots/facts"
import { formatNumber, formatPercent, formatSignedUsd, formatUsd } from "@/features/bots/format"
import { directionLabel, reasonLabel } from "@/features/bots/trade-labels"
import { botChoicesQuery } from "@/features/journal/queries"
import { cn } from "@/lib/utils"
import { PortfolioLoadFailure } from "./load-failure"
import { modes } from "./modes"
import { analysisQuery } from "./queries"
import { analysisSearch, type AnalysisSearch } from "./search"
import { botCount, formatUtcDay } from "./values"

const periods: Record<AnalysisPeriod, string> = {
  "7d": "Ultimi 7 giorni",
  "30d": "Ultimi 30 giorni",
  "90d": "Ultimi 90 giorni",
  "365d": "Ultimi 365 giorni",
  all: "Dall’inizio",
}

const dayLength = 24 * 60 * 60 * 1000

export function AnalysisScreen({ scope, search }: { scope: string; search: AnalysisSearch }) {
  const { data, error, isPlaceholderData, refetch } = useQuery(analysisQuery(scope, search))
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <PageHeading title="Analisi" />
      <p className="mt-3 max-w-2xl text-muted-foreground">
        Risultati delle operazioni chiuse, al netto di commissioni e funding. Ogni operazione conta nel giorno in cui si chiude, in ora UTC.
      </p>
      <Filters scope={scope} search={search} />
      <div className={cn("mt-10", isPlaceholderData && "opacity-60")} aria-busy={isPlaceholderData}>
        {error ? <PortfolioLoadFailure error={error} retry={() => void refetch()} /> : data ? <Report analysis={data} single={search.botId !== undefined} /> : <Loading />}
      </div>
    </main>
  )
}

function Filters({ scope, search }: { scope: string; search: AnalysisSearch }) {
  const navigate = useNavigate()
  const { data: bots } = useQuery(botChoicesQuery(scope))
  const change = (field: keyof AnalysisSearch, value: string) =>
    void navigate({ to: "/analysis", search: analysisSearch({ ...search, [field]: value }), resetScroll: false })
  return (
    <form role="search" aria-label="Filtra l’analisi" onSubmit={(event) => event.preventDefault()} className="mt-8 flex flex-wrap gap-4 [&>*]:w-56">
      <FormField label="Periodo">
        {(attributes) => (
          <NativeSelect {...attributes} value={search.period ?? "30d"} onChange={(event) => change("period", event.target.value)} className="bg-card">
            {Object.entries(periods).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </NativeSelect>
        )}
      </FormField>
      <FormField label="Tipo di operazioni">
        {(attributes) => (
          <NativeSelect {...attributes} value={search.mode ?? "paper"} onChange={(event) => change("mode", event.target.value)} className="bg-card">
            {zBotMode.options.map((mode) => <option key={mode} value={mode}>{modes[mode].label}</option>)}
          </NativeSelect>
        )}
      </FormField>
      <FormField label="Bot">
        {(attributes) => (
          <NativeSelect {...attributes} value={search.botId ?? ""} onChange={(event) => change("botId", event.target.value)} className="bg-card">
            <option value="">Tutti</option>
            {bots?.items.map(({ id, settings }) => <option key={id} value={id}>{settings.name}</option>)}
            {search.botId && !bots?.items.some(({ id }) => id === search.botId) && <option value={search.botId}>Bot selezionato</option>}
          </NativeSelect>
        )}
      </FormField>
    </form>
  )
}

function Report({ analysis, single }: { analysis: Analysis; single: boolean }) {
  const { summary } = analysis
  const optional = (amount: string | undefined, format = formatSignedUsd) => amount === undefined ? "–" : format(amount)
  return (
    <>
      {analysis.unreadableBots > 0 && (
        <p role="alert" className="mb-6 text-sm text-destructive">
          L’analisi non comprende {botCount(analysis.unreadableBots)}: le operazioni salvate non si possono leggere e il file va controllato sul server.
        </p>
      )}
      {summary.closedTrades === 0 ? (
        <p role="status" className="rounded-xl bg-card p-6 text-muted-foreground ring-1 ring-foreground/10">
          {analysis.countedBots === 0 ? "Nessun bot avviato corrisponde ai filtri." : "Nessuna operazione chiusa in questo periodo."}
        </p>
      ) : (
        <>
          <p className="text-4xl font-semibold tracking-[-0.04em] md:text-5xl">
            {formatSignedUsd(summary.netUsd)}{" "}
            <span className="block text-base font-medium tracking-normal text-muted-foreground sm:inline">
              {summary.closedTrades === 1 ? "da 1 operazione" : `da ${formatNumber(summary.closedTrades)} operazioni`}, {modes[analysis.mode].label.toLowerCase()}
            </span>
          </p>
          <Curve analysis={analysis} />
          <div className="mt-10 grid gap-x-12 gap-y-10 md:grid-cols-2">
            <Facts level="h2" title="Operazioni" rows={[
              ["In guadagno", `${formatNumber(summary.winningTrades)} (${formatPercent(summary.winningTrades / summary.closedTrades, 0)})`],
              ["In perdita", formatNumber(summary.losingTrades)],
              ["Risultato medio", optional(summary.averageUsd)],
              ["Guadagno medio", optional(summary.averageWinUsd)],
              ["Perdita media", optional(summary.averageLossUsd)],
              ["Migliore", optional(summary.bestUsd)],
              ["Peggiore", optional(summary.worstUsd)],
            ]} />
            <Facts level="h2" title="Risultato e rischio" rows={[
              ["Somma dei guadagni", formatSignedUsd(summary.profitUsd)],
              ["Somma delle perdite", formatSignedUsd(summary.lossUsd)],
              ["Guadagni per ogni dollaro perso", summary.profitFactor === undefined ? "Nessuna perdita" : formatUsd(String(summary.profitFactor))],
              ["Calo massimo dal punto più alto", formatUsd(summary.maxDrawdownUsd)],
              ["Commissioni, già incluse", formatUsd(summary.feesUsd)],
              ["Funding pagato, già incluso", formatUsd(summary.fundingUsd)],
            ]} />
          </div>
          <div className="mt-10 grid gap-x-12 gap-y-10 md:grid-cols-2">
            {!single && <Slices title="Per bot" slices={analysis.byBot} label={({ key, label }) => <Link to="/bots/$botId" params={{ botId: key }} className="underline underline-offset-4">{label}</Link>} />}
            {!single && <Slices title="Per mercato" slices={analysis.byMarket} />}
            <Slices title="Per direzione" slices={analysis.byDirection} label={({ key }) => directionLabel(key === "long" ? "long" : "short")} />
            <Slices title="Per motivo di chiusura" slices={analysis.byExitReason} label={({ key }) => key === "" ? "Non indicato" : reasonLabel(key)} />
          </div>
        </>
      )}
    </>
  )
}

const tradeCount = (count: number) => count === 1 ? "1 operazione" : `${count} operazioni`

function Curve({ analysis: { days, from, to } }: { analysis: Analysis }) {
  const points = days.map(({ day, netUsd, cumulativeUsd, closedTrades }) => ({
    time: Date.parse(day), value: Number(cumulativeUsd), detail: `${formatSignedUsd(netUsd)} nel giorno, ${tradeCount(closedTrades)}`,
  }))
  // Without a first day of the period, one day of margin shows the first result as a change from zero.
  const start = from === undefined ? (points[0]?.time ?? 0) - dayLength : Date.parse(from)
  return (
    <section aria-labelledby="curve" className="mt-8">
      <h2 id="curve" className="font-semibold">Risultato cumulato nel periodo</h2>
      <div className="mt-3 rounded-xl bg-card p-4 ring-1 ring-foreground/10">
        <TimeChart label="Risultato cumulato per giorno" points={points} start={start} end={Date.parse(to)} step
          formatValue={(value) => formatUsd(String(value))} formatTime={formatUtcDay} />
      </div>
      <details className="mt-3 text-sm">
        <summary className="w-fit cursor-pointer rounded-lg underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring">Valori per giorno</summary>
        <div className="mt-3 max-h-96 overflow-y-auto" tabIndex={0} role="region" aria-label="Valori per giorno">
          <table className="w-full tabular-nums">
            <thead>
              <tr className="border-y border-border text-left text-muted-foreground [&>th]:py-2.5 [&>th]:font-normal">
                <th scope="col">Giorno</th>
                <th scope="col" className="text-right">Operazioni</th>
                <th scope="col" className="text-right">Risultato</th>
                <th scope="col" className="text-right">Cumulato</th>
              </tr>
            </thead>
            <tbody>
              {days.toReversed().map(({ day, closedTrades, netUsd, cumulativeUsd }) => (
                <tr key={day} className="border-b border-border [&>td]:py-2.5 [&>td]:text-right">
                  <th scope="row" className="text-left font-normal"><time dateTime={day}>{formatUtcDay(Date.parse(day))}</time></th>
                  <td>{formatNumber(closedTrades)}</td>
                  <td className={cn(Number(netUsd) < 0 && "text-destructive")}>{formatSignedUsd(netUsd)}</td>
                  <td>{formatSignedUsd(cumulativeUsd)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
    </section>
  )
}

function Slices({ title, slices, label = (slice) => slice.label }: { title: string; slices: AnalysisSlice[]; label?: (slice: AnalysisSlice) => ReactNode }) {
  return (
    <section aria-label={title}>
      <h2 className="font-semibold">{title}</h2>
      <table className="mt-3 w-full text-sm tabular-nums">
        <thead>
          <tr className="border-y border-border text-left text-muted-foreground [&>th]:py-2.5 [&>th]:font-normal">
            <th scope="col"><span className="sr-only">Voce</span></th>
            <th scope="col" className="px-3 text-right">Operazioni</th>
            <th scope="col" className="px-3 text-right">In guadagno</th>
            <th scope="col" className="text-right">Risultato</th>
          </tr>
        </thead>
        <tbody>
          {slices.map((slice) => (
            <tr key={slice.key} className="border-b border-border [&>*]:py-2.5">
              <th scope="row" className="text-left font-medium wrap-anywhere">
                {label(slice)}
              </th>
              <td className="px-3 text-right">{formatNumber(slice.closedTrades)}</td>
              <td className="px-3 text-right">{formatPercent(slice.winningTrades / slice.closedTrades, 0)}</td>
              <td className={cn("text-right font-medium", Number(slice.netUsd) < 0 && "text-destructive")}>{formatSignedUsd(slice.netUsd)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}
