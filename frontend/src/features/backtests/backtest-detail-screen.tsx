import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Copy } from "lucide-react"
import { useEffect, useRef } from "react"
import type { Backtest, BacktestReport, BacktestSummary } from "@/api/generated/types.gen"
import { HTTPError } from "@/api/http"
import { Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { Button, buttonVariants } from "@/components/ui/button"
import { Facts } from "@/features/bots/facts"
import { formatDateTime, formatNumber, formatPercent, formatSignedUsd, formatUsd } from "@/features/bots/format"
import { riskFacts } from "@/features/bots/settings-facts"
import { StatusBadge } from "@/features/bots/status-badge"
import { TradeTable } from "@/features/bots/trade-table"
import { formatUtcDay, signedPercent } from "@/features/portfolio/values"
import { cn } from "@/lib/utils"
import { botValues } from "./backtest-form-model"
import { EquityChart } from "./equity-chart"
import { BacktestLoadFailure } from "./load-failure"
import { backtestListKey, backtestQuery, backtestReportQuery, backtestTradesQuery, cancelBacktest, isActive } from "./queries"
import { backtestStatus, formatPeriod, strategies, strategyFacts } from "./values"

export function BacktestDetailScreen({ scope, backtestId, before }: { scope: string; backtestId: string; before?: number }) {
  const { data, error, refetch } = useQuery(backtestQuery(scope, backtestId))
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <Link to="/backtests" className="mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4">Tutti i backtest</Link>
      {error ? <BacktestLoadFailure error={error} retry={() => void refetch()} />
        : data ? <Detail scope={scope} backtest={data} before={before} /> : <Loading />}
    </main>
  )
}

function Detail({ scope, backtest, before }: { scope: string; backtest: Backtest; before?: number }) {
  const { backtestId, settings, summary } = backtest
  const { strategy } = settings
  return (
    <>
      <PageHeading title={settings.name}>
        <Link to="/backtests/new" search={{ backtestId }} className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4")}>
          <Copy aria-hidden="true" />
          Ripeti con modifiche
        </Link>
      </PageHeading>
      <p className="mt-3 text-muted-foreground">{settings.market} · {strategies[strategy.kind].name} · {formatPeriod(settings)}</p>
      <Status scope={scope} backtest={backtest} />
      {summary && <Results scope={scope} backtest={backtest} summary={summary} before={before} />}
      <h2 className="mt-12 text-xl font-semibold">Configurazione</h2>
      <div className="mt-6 grid gap-x-12 gap-y-10 md:grid-cols-3">
        <Facts title="Mercato e periodo" rows={[
          ["Simbolo", settings.market],
          ["Capitale", formatUsd(settings.capitalUsd)],
          ["Dal", formatUtcDay(Date.parse(settings.from))],
          ["Al, compreso", formatUtcDay(Date.parse(settings.to))],
        ]} />
        <Facts title={`Strategia ${strategies[strategy.kind].name}`} rows={strategyFacts(strategy)} />
        <Facts title="Limiti di rischio" rows={riskFacts(settings.risk)} />
      </div>
      {strategy.kind === "regimeRouter" ? (
        <p className="mt-8 max-w-prose text-sm text-muted-foreground">Regime Router funziona solo nei backtest: per ora nessun bot, paper o live, può eseguirla.</p>
      ) : botValues(settings) && (
        <Link to="/bots/new" search={{ backtestId }} className="mt-8 inline-block underline underline-offset-4">Crea un bot paper con questa configurazione</Link>
      )}
    </>
  )
}

function Status({ scope, backtest }: { scope: string; backtest: Backtest }) {
  const client = useQueryClient()
  const element = useRef<HTMLDivElement>(null)
  const request = useRef<AbortController>(null)
  useEffect(() => () => request.current?.abort(), [])
  const detail = backtestQuery(scope, backtest.backtestId).queryKey
  const cancel = useMutation({
    mutationFn: async () => {
      request.current = new AbortController()
      // A read that started before the request would bring back the previous state.
      await client.cancelQueries({ queryKey: detail })
      return cancelBacktest(backtest.backtestId, request.current.signal)
    },
    meta: { sessionScope: scope },
    onSuccess: (current) => {
      client.setQueryData(detail, current)
      // The button that was pressed goes away.
      element.current?.focus()
    },
    onError: () => void client.invalidateQueries({ queryKey: detail }),
    onSettled: () => void client.invalidateQueries({ queryKey: backtestListKey(scope) }),
  })
  const status = backtestStatus(backtest)
  const active = isActive(backtest)
  const { finishedAt, error, progress } = backtest
  // It may have finished in the meantime, which the new state already says.
  const failed = cancel.isError && !(cancel.error instanceof HTTPError && cancel.error.code === "backtest_finished")
  return (
    <section aria-label="Stato" className="mt-8 rounded-xl bg-card p-5 ring-1 ring-foreground/10 md:p-6">
      <div className="flex flex-wrap items-center justify-between gap-x-8 gap-y-4">
        <div ref={element} tabIndex={-1} className="min-w-0 outline-none">
          <StatusBadge status={status} />
          {status.detail && <p className="mt-1 max-w-prose text-sm text-muted-foreground">{status.detail}</p>}
          {finishedAt && <p className="mt-1 text-sm text-muted-foreground">Terminato il <time dateTime={finishedAt}>{formatDateTime(finishedAt)}</time></p>}
        </div>
        {active && (
          <Button type="button" variant="outline" className="h-11 px-4" disabled={cancel.isPending} onClick={() => cancel.mutate()}>Annulla backtest</Button>
        )}
      </div>
      {/* Announces the changes of state only, not each step of the progress. */}
      <p role="status" className="sr-only">{status.label.replace(/,.*/, "")}</p>
      {active && progress !== undefined && (
        <progress aria-label="Avanzamento" max={1} value={progress} className="mt-4 h-2 w-full appearance-none overflow-hidden rounded-full bg-secondary ring-1 ring-muted-foreground ring-inset [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:bg-transparent [&::-webkit-progress-value]:bg-primary" />
      )}
      {backtest.state === "failed" && error && (
        <p className="mt-4 border-t border-border pt-4 text-sm wrap-anywhere"><span className="text-muted-foreground">Dettaglio tecnico: </span>{error.message}</p>
      )}
      {failed && <p role="alert" className="mt-4 text-sm text-destructive">L’annullamento non è stato confermato. Controlla lo stato e riprova.</p>}
    </section>
  )
}

function Results({ scope, backtest, summary, before }: { scope: string; backtest: Backtest; summary: BacktestSummary; before?: number }) {
  const { backtestId, settings } = backtest
  const { data: report, error, refetch } = useQuery(backtestReportQuery(scope, backtestId))
  const limit = settings.risk.maxDrawdown
  return (
    <section aria-label="Risultati" className="mt-10">
      <h2 className="text-xl font-semibold">Risultati</h2>
      <p className="mt-5 text-4xl font-semibold tracking-[-0.04em] tabular-nums">
        {formatSignedUsd(summary.netPnlUsd)}{" "}
        <span className="block text-base font-medium tracking-normal text-muted-foreground sm:inline">{signedPercent(summary.netReturn)} sul capitale</span>
      </p>
      {summary.maxDrawdown >= limit && (
        <p className="mt-4 max-w-prose rounded-xl bg-secondary p-4 text-sm">
          Il calo massimo ha raggiunto il tuo limite del {formatPercent(limit)}. Da quel punto la strategia può aver smesso di aprire operazioni, quindi il resto del periodo dice poco.
        </p>
      )}
      <div className="mt-6">
        {report ? <Curve report={report} capitalUsd={settings.capitalUsd} /> : error ? <BacktestLoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
      </div>
      <div className="mt-10 grid gap-x-12 gap-y-10 md:grid-cols-2">
        <Facts title="Rendimento e rischio" rows={[
          ["Capitale finale", formatUsd(summary.finalEquityUsd)],
          ["Variazione del mercato nello stesso periodo", summary.marketReturn === undefined ? "–" : signedPercent(summary.marketReturn)],
          ["Calo massimo dal punto più alto", formatPercent(summary.maxDrawdown, 2)],
          ["Tempo con una posizione aperta", formatPercent(summary.exposure, 0)],
          ["Commissioni, già incluse", formatUsd(summary.feesUsd)],
          ["Funding pagato, già incluso", formatUsd(summary.fundingUsd)],
        ]} />
        <Facts title="Operazioni" rows={[
          ["Chiuse", formatNumber(summary.closedTrades)],
          ["In guadagno", summary.winRate === undefined ? "Nessuna chiusa" : `${formatNumber(summary.winningTrades)} (${formatPercent(summary.winRate, 0)})`],
          ["Guadagni per ogni dollaro perso", summary.profitFactor === undefined ? "–" : formatUsd(String(summary.profitFactor))],
          ["Risultato medio", summary.expectancyR === undefined ? "–" : `${formatNumber(Math.round(summary.expectancyR * 100) / 100)} × rischio`],
          ["Alla fine del periodo", summary.openAtEnd ? "Una posizione ancora aperta" : "Nessuna posizione aperta"],
        ]} />
      </div>
      <Trades scope={scope} backtestId={backtestId} before={before} />
      {report && <Assumptions report={report} />}
    </section>
  )
}

function Curve({ report, capitalUsd }: { report: BacktestReport; capitalUsd: string }) {
  // The last point of each UTC day.
  const days = [...new Map(report.curve.map((point) => [point.at.slice(0, 10), point])).values()]
  return (
    <section aria-labelledby="curve">
      <h3 id="curve" className="mb-3 font-semibold">Capitale nel tempo</h3>
      <EquityChart label="Capitale simulato nel tempo" report={report} capitalUsd={capitalUsd} />
      <details className="mt-3 text-sm">
        <summary className="w-fit cursor-pointer rounded-lg underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring">Valori per giorno</summary>
        <div className="mt-3 max-h-96 overflow-y-auto" tabIndex={0} role="region" aria-label="Valori per giorno">
          <table className="w-full tabular-nums">
            <thead>
              <tr className="border-y border-border text-left text-muted-foreground [&>th]:py-2.5 [&>th]:font-normal">
                <th scope="col">Giorno</th>
                <th scope="col" className="text-right">Capitale</th>
                <th scope="col" className="text-right">Sotto il punto più alto</th>
              </tr>
            </thead>
            <tbody>
              {days.toReversed().map(({ at, equityUsd, drawdown }) => (
                <tr key={at} className="border-b border-border [&>td]:py-2.5 [&>td]:text-right">
                  <th scope="row" className="text-left font-normal"><time dateTime={at}>{formatUtcDay(Date.parse(at))}</time></th>
                  <td>{formatUsd(equityUsd)}</td>
                  <td>{formatPercent(drawdown, 2)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
    </section>
  )
}

function Trades({ scope, backtestId, before }: { scope: string; backtestId: string; before?: number }) {
  const { data, error, refetch } = useQuery(backtestTradesQuery(scope, backtestId, before))
  const link = { to: "/backtests/$backtestId", params: { backtestId }, resetScroll: false, className: "underline underline-offset-4" } as const
  return (
    <section aria-labelledby="trades" className="mt-10">
      <h3 id="trades" className="font-semibold">Operazioni simulate</h3>
      <div className="mt-3">
        {data ? <TradeTable trades={data.items} /> : error ? <BacktestLoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
      </div>
      {(before !== undefined || data?.next !== undefined) && (
        <nav aria-label="Pagine delle operazioni" className="mt-4 flex gap-6 text-sm">
          {before !== undefined && <Link {...link}>Torna alle più recenti</Link>}
          {data?.next !== undefined && <Link {...link} search={{ before: data.next }}>Operazioni precedenti</Link>}
        </nav>
      )}
    </section>
  )
}

const basisPoints = (value: number) => formatPercent(value / 10_000, 3)

function Assumptions({ report: { assumptions, engineVersion, resultHash, datasetHash } }: { report: BacktestReport }) {
  return (
    <details className="mt-10 text-sm">
      <summary className="w-fit cursor-pointer rounded-lg font-semibold underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring">Come è stato simulato</summary>
      <p className="mt-3 max-w-prose text-muted-foreground">
        La simulazione usa candele da 5 minuti e non conosce il libro ordini del passato: assume che ci sia sempre abbastanza liquidità. Se stop e obiettivo cadono nella stessa candela, conta lo stop.
      </p>
      <dl className="mt-4 divide-y divide-border border-y border-border">
        {[
          ["Dati storici", assumptions.source === "lighter" ? "Lighter" : assumptions.source],
          ["Commissione", basisPoints(assumptions.feeBps)],
          ["Differenza tra acquisto e vendita", basisPoints(assumptions.spreadBps)],
          ["Scostamento del prezzo all’esecuzione", basisPoints(assumptions.slippageBps)],
          ["Funding", assumptions.fundingComplete ? "Tassi storici di ogni ora" : "Incompleto"],
          ["Versione del motore", engineVersion],
          ["Impronta dei dati", datasetHash],
          ["Impronta del risultato", resultHash],
        ].map(([label, value]) => (
          <div key={label} className="flex flex-wrap justify-between gap-x-4 py-2.5">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="min-w-0 font-medium wrap-anywhere">{value}</dd>
          </div>
        ))}
      </dl>
    </details>
  )
}
