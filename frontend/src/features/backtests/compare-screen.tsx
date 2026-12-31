import { useQueries } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { ReactNode } from "react"
import type { Backtest, BacktestReport, BacktestSummary } from "@/api/generated/types.gen"
import { Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { formatNumber, formatPercent, formatSignedUsd, formatUsd } from "@/features/bots/format"
import { riskFacts } from "@/features/bots/settings-facts"
import { signedPercent } from "@/features/portfolio/values"
import { cn } from "@/lib/utils"
import { EquityChart, equityRange } from "./equity-chart"
import { BacktestLoadFailure } from "./load-failure"
import { backtestQuery, backtestReportQuery } from "./queries"
import { formatPeriod, strategies, strategyFacts } from "./values"

export function CompareScreen({ scope, ids }: { scope: string; ids: string[] }) {
  const backtests = useQueries({ queries: ids.map((id) => backtestQuery(scope, id)) })
  const failed = backtests.find(({ error }) => error)
  const loaded = backtests.flatMap(({ data }) => data ? [data] : [])
  const completed = loaded.flatMap((backtest) => backtest.summary ? [{ backtest, summary: backtest.summary }] : [])
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <Link to="/backtests" className="mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4">Tutti i backtest</Link>
      <PageHeading title="Confronto" />
      <div className="mt-8">
        {ids.length < 2 ? <p>Scegli almeno due backtest completati dall’elenco.</p>
          : failed ? <BacktestLoadFailure error={failed.error} retry={() => { backtests.forEach(({ refetch }) => void refetch()) }} />
          : loaded.length < ids.length ? <Loading />
          : completed.length < ids.length ? <p role="alert">Solo i backtest completati si possono confrontare.</p>
          : <Comparison scope={scope} entries={completed} />}
      </div>
    </main>
  )
}

type Entry = { backtest: Backtest; summary: BacktestSummary }

const metrics: [label: string, value: (summary: BacktestSummary) => ReactNode][] = [
  ["Risultato", ({ netPnlUsd, netReturn }) => <><span className={cn("font-medium", netReturn < 0 && "text-destructive")}>{signedPercent(netReturn)}</span> <span className="block text-muted-foreground">{formatSignedUsd(netPnlUsd)}</span></>],
  ["Variazione del mercato", ({ marketReturn }) => marketReturn === undefined ? "–" : signedPercent(marketReturn)],
  ["Calo massimo", ({ maxDrawdown }) => formatPercent(maxDrawdown, 2)],
  ["Operazioni chiuse", ({ closedTrades }) => formatNumber(closedTrades)],
  ["In guadagno", ({ winRate }) => winRate === undefined ? "–" : formatPercent(winRate, 0)],
  ["Guadagni per ogni dollaro perso", ({ profitFactor }) => profitFactor === undefined ? "–" : formatUsd(String(profitFactor))],
  ["Tempo con una posizione aperta", ({ exposure }) => formatPercent(exposure, 0)],
  ["Commissioni e funding", ({ feesUsd, fundingUsd }) => formatUsd(String(Number(feesUsd) + Number(fundingUsd)))],
]

/** The settings that are not equal in all the backtests, with one value for each. */
function differences(entries: Entry[]) {
  const settings = entries.map(({ backtest: { settings } }) => new Map<string, ReactNode>([
    ["Mercato", settings.market],
    ["Periodo", formatPeriod(settings)],
    ["Capitale", formatUsd(settings.capitalUsd)],
    ["Strategia", strategies[settings.strategy.kind].name],
    ...strategyFacts(settings.strategy),
    ...riskFacts(settings.risk),
  ]))
  const labels = [...new Set(settings.flatMap((values) => [...values.keys()]))]
  return labels
    .map((label) => ({ label, values: settings.map((values) => values.get(label) ?? "–") }))
    .filter(({ values }) => new Set(values).size > 1)
}

function Comparison({ scope, entries }: { scope: string; entries: Entry[] }) {
  const different = differences(entries)
  const unfair = different.map(({ label }) => label).filter((label) => ["Mercato", "Periodo", "Capitale"].includes(label))
  return (
    <>
      {unfair.length > 0 && (
        <p className="mb-6 max-w-prose rounded-xl bg-secondary p-4 text-sm">
          Questi backtest non partono dalle stesse condizioni ({unfair.join(", ").toLowerCase()}): le differenze non dipendono solo dalla strategia.
        </p>
      )}
      <div className="overflow-x-auto outline-none focus-visible:ring-3 focus-visible:ring-ring" tabIndex={0} role="region" aria-label="Tabella del confronto">
        <table className="w-full min-w-xl text-sm tabular-nums [&_td]:px-3 [&_td]:py-2.5 [&_td]:text-right [&_td]:align-top [&_th]:py-2.5">
          <thead>
            <tr className="border-y border-border align-top">
              <th scope="col" className="text-left font-normal text-muted-foreground">Backtest</th>
              {entries.map(({ backtest: { backtestId, settings } }) => (
                <th key={backtestId} scope="col" className="px-3 text-right font-medium">
                  <Link to="/backtests/$backtestId" params={{ backtestId }} className="wrap-anywhere underline underline-offset-4">{settings.name}</Link>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {metrics.map(([label, value]) => (
              <tr key={label} className="border-b border-border">
                <th scope="row" className="text-left font-normal text-muted-foreground">{label}</th>
                {entries.map(({ backtest, summary }) => <td key={backtest.backtestId}>{value(summary)}</td>)}
              </tr>
            ))}
          </tbody>
          <tbody>
            <tr>
              <th scope="colgroup" colSpan={entries.length + 1} className="pt-8! text-left text-base font-semibold">
                {different.length === 0 ? "La configurazione è identica" : "Configurazione, solo ciò che cambia"}
              </th>
            </tr>
            {different.map(({ label, values }) => (
              <tr key={label} className="border-y border-border">
                <th scope="row" className="text-left font-normal text-muted-foreground">{label}</th>
                {values.map((value, index) => <td key={entries[index]?.backtest.backtestId}>{value}</td>)}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <Curves scope={scope} entries={entries} />
    </>
  )
}

function Curves({ scope, entries }: { scope: string; entries: Entry[] }) {
  const reports = useQueries({ queries: entries.map(({ backtest }) => backtestReportQuery(scope, backtest.backtestId)) })
  const failed = reports.find(({ error }) => error)
  const loaded = reports.flatMap(({ data }): BacktestReport[] => data ? [data] : [])
  const range = loaded.length === entries.length ? equityRange(loaded) : undefined
  return (
    <section aria-labelledby="curves" className="mt-10">
      <h2 id="curves" className="text-xl font-semibold">Capitale nel tempo</h2>
      <p className="mt-1 text-sm text-muted-foreground">I grafici usano la stessa scala dei valori.</p>
      <div className="mt-5">
        {failed ? <BacktestLoadFailure error={failed.error} retry={() => { reports.forEach(({ refetch }) => void refetch()) }} />
          : !range ? <Loading />
          : (
            <div className="grid gap-6 md:grid-cols-2">
              {entries.map(({ backtest: { backtestId, settings } }, index) => {
                const report = loaded[index]
                return report && (
                  <div key={backtestId} className="min-w-0">
                    <h3 className="mb-3 font-medium wrap-anywhere">{settings.name}</h3>
                    <EquityChart label={`Capitale simulato di ${settings.name}`} report={report} capitalUsd={settings.capitalUsd} range={range} />
                  </div>
                )
              })}
            </div>
          )}
      </div>
    </section>
  )
}
