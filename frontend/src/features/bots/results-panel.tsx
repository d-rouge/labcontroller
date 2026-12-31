import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { BotResults, BotTrade } from "@/api/generated/types.gen"
import { HTTPError } from "@/api/http"
import { cn } from "@/lib/utils"
import { Facts } from "./facts"
import { formatDateTime, formatNumber, formatPercent, formatPrice, formatSignedUsd, formatUsd } from "./format"
import { LoadFailure, Loading } from "./load-status"
import { botResultsQuery, botRunQuery, botTradesQuery } from "./queries"
import { directionLabel, reasonLabel } from "./trade-labels"

export function ResultsPanel({ scope, botId, before }: { scope: string; botId: string; before?: number }) {
  const { data: run } = useQuery(botRunQuery(scope, botId))
  const enabled = run !== undefined && run.state !== "neverStarted"
  const { data, error, refetch } = useQuery({ ...botResultsQuery(scope, botId), enabled })
  if (!enabled) return null
  return (
    <section aria-label="Risultati" className="mt-10">
      <h2 className="text-xl font-semibold">Risultati</h2>
      {data ? <Results botId={botId} results={data} /> : (
        <div className="mt-4">
          {error ? <ResultsFailure error={error} retry={() => void refetch()} /> : <Loading />}
        </div>
      )}
      <Trades scope={scope} botId={botId} before={before} />
    </section>
  )
}

function ResultsFailure({ error, retry }: { error: unknown; retry: () => void }) {
  if (error instanceof HTTPError && error.code === "ledger_unreadable") {
    return <p role="alert" className="text-sm text-destructive">I risultati salvati dal bot non si possono leggere. Il file va controllato sul server.</p>
  }
  return <LoadFailure error={error} retry={retry} />
}

function Results({ botId, results }: { botId: string; results: BotResults }) {
  const { position } = results
  const gain = (Number(results.equityUsd) - Number(results.capitalUsd)) / Number(results.capitalUsd)
  return (
    <>
      <p className="mt-1 text-sm text-muted-foreground">
        {results.asOf ? <>Aggiornati al <time dateTime={results.asOf}>{formatDateTime(results.asOf)}</time></> : "Il bot non ha ancora salvato risultati."}
        {results.fundingPending && " · Il funding più recente potrebbe mancare."}
      </p>
      <p className="mt-5 text-4xl font-semibold tracking-[-0.04em] tabular-nums">
        {formatUsd(results.equityUsd)}{" "}
        <span className="text-base font-medium tracking-normal text-muted-foreground">{gain > 0 && "+"}{formatPercent(gain, 2)} sul capitale</span>
      </p>
      <div className="mt-6 grid gap-x-12 gap-y-10 md:grid-cols-2">
        <Facts title="Conto simulato" rows={[
          ["Capitale iniziale", formatUsd(results.capitalUsd)],
          ["Risultato realizzato", formatSignedUsd(results.realizedPnlUsd)],
          ["Risultato della posizione aperta", formatSignedUsd(results.unrealizedPnlUsd)],
          ["Commissioni, già incluse", formatUsd(results.feesUsd)],
          ["Funding pagato, già incluso", formatUsd(results.fundingUsd)],
          ["Operazioni chiuse", formatNumber(results.closedTrades)],
          ["In guadagno", results.closedTrades === 0 ? "Nessuna chiusa" : `${formatNumber(results.winningTrades)} (${formatPercent(results.winningTrades / results.closedTrades, 0)})`],
        ]} />
        {position ? (
          <Facts title="Posizione aperta" rows={[
            ["Direzione", directionLabel(position.direction)],
            ["Quantità", formatPrice(position.quantity)],
            ["Prezzo di ingresso", formatPrice(position.entryPrice)],
            ["Prezzo attuale", formatPrice(position.markPrice)],
            ["Stop", formatPrice(position.stopPrice)],
            ["Obiettivo", position.targetPrice === undefined ? "Nessuno" : formatPrice(position.targetPrice)],
            ["Aperta", <Link key="trade" to="/bots/$botId/trades/$tradeId" params={{ botId, tradeId: position.tradeId }} className="underline underline-offset-4">{formatDateTime(position.openedAt)}</Link>],
          ]} />
        ) : (
          <section>
            <h3 className="font-semibold">Posizione aperta</h3>
            <p className="mt-3 text-sm text-muted-foreground">Nessuna.</p>
          </section>
        )}
      </div>
    </>
  )
}

function Trades({ scope, botId, before }: { scope: string; botId: string; before?: number }) {
  const { data, error, refetch } = useQuery(botTradesQuery(scope, botId, before))
  return (
    <section aria-labelledby="trades" className="mt-10">
      <h3 id="trades" className="font-semibold">Operazioni</h3>
      <div className="mt-3">
        {data ? <TradeTable botId={botId} trades={data.items} /> : error ? <ResultsFailure error={error} retry={() => void refetch()} /> : <Loading />}
      </div>
      {(before !== undefined || data?.next !== undefined) && (
        <nav aria-label="Pagine delle operazioni" className="mt-4 flex gap-6 text-sm">
          {before !== undefined && <Link to="/bots/$botId" params={{ botId }} resetScroll={false} className="underline underline-offset-4">Torna alle più recenti</Link>}
          {data?.next !== undefined && <Link to="/bots/$botId" params={{ botId }} search={{ before: data.next }} resetScroll={false} className="underline underline-offset-4">Operazioni precedenti</Link>}
        </nav>
      )}
    </section>
  )
}

function TradeTable({ botId, trades }: { botId: string; trades: BotTrade[] }) {
  if (trades.length === 0) return <p className="text-sm text-muted-foreground">Nessuna operazione.</p>
  const wide = "hidden sm:table-cell"
  return (
    <table className="w-full text-sm tabular-nums">
      <thead>
        <tr className="border-y border-border text-left text-muted-foreground [&>th]:py-2.5 [&>th]:pr-4 [&>th]:font-normal">
          <th scope="col">Apertura</th>
          <th scope="col">Direzione</th>
          <th scope="col" className={wide}>Ingresso</th>
          <th scope="col" className={wide}>Uscita</th>
          <th scope="col" className={wide}>Chiusa per</th>
          <th scope="col" className="!pr-0 text-right">Risultato</th>
        </tr>
      </thead>
      <tbody>
        {trades.map((trade) => (
          <tr key={trade.tradeId} className="border-b border-border [&>td]:py-2.5 [&>td]:pr-4">
            <td>
              <Link to="/bots/$botId/trades/$tradeId" params={{ botId, tradeId: trade.tradeId }} className="underline underline-offset-4">
                {formatDateTime(trade.openedAt)}
              </Link>
            </td>
            <td>{trade.direction === "long" ? "Long" : "Short"}</td>
            <td className={wide}>{formatPrice(trade.entryPrice)}</td>
            <td className={wide}>{trade.exitPrice === undefined ? "–" : formatPrice(trade.exitPrice)}</td>
            <td className={wide}>{trade.closedAt === undefined ? "Ancora aperta" : trade.exitReason && reasonLabel(trade.exitReason)}</td>
            <td className={cn("!pr-0 text-right font-medium", Number(trade.pnlUsd) < 0 && "text-destructive")}>{formatSignedUsd(trade.pnlUsd)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
