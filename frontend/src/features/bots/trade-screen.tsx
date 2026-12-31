import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { NotebookPen } from "lucide-react"
import type { BotTrade } from "@/api/generated/types.gen"
import { HTTPError } from "@/api/http"
import { PageHeading } from "@/components/page-heading"
import { buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { Facts } from "./facts"
import { formatAveragePrice, formatDateTime, formatPrice, formatSignedUsd, formatUsd } from "./format"
import { LoadFailure, Loading } from "./load-status"
import { botTradeQuery } from "./queries"
import { directionLabel, kindLabel, reasonLabel } from "./trade-labels"

export function TradeScreen({ scope, botId, tradeId }: { scope: string; botId: string; tradeId: string }) {
  const { data, error, refetch } = useQuery(botTradeQuery(scope, botId, tradeId))
  const missing = error instanceof HTTPError && (error.code === "trade_not_found" || error.code === "bot_never_started")
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <Link to="/bots/$botId" params={{ botId }} className="mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4">Torna al bot</Link>
      {data ? <Trade botId={botId} trade={data} />
        : missing ? <p role="alert">Questo bot non ha l’operazione che cerchi.</p>
        : error ? <LoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
    </main>
  )
}

function Trade({ botId, trade }: { botId: string; trade: BotTrade }) {
  const { tradeId } = trade
  return (
    <>
      <PageHeading title={`Operazione ${trade.number}`}>
        <Link to="/journal/new" search={{ botId, tradeId }} className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4")}>
          <NotebookPen aria-hidden="true" />
          Scrivi una nota
        </Link>
      </PageHeading>
      <p className="mt-3 text-muted-foreground">
        {directionLabel(trade.direction)} · {trade.closedAt === undefined ? "Ancora aperta" : <>Chiusa il <time dateTime={trade.closedAt}>{formatDateTime(trade.closedAt)}</time></>}
      </p>
      <div className="mt-8 grid gap-x-12 gap-y-10 md:grid-cols-2">
        <Facts level="h2" title="Prezzi" rows={[
          ["Aperta", formatDateTime(trade.openedAt)],
          ["Quantità", formatPrice(trade.quantity)],
          ["Ingresso", formatPrice(trade.entryPrice)],
          ["Uscita media", trade.exitPrice === undefined ? "–" : formatAveragePrice(trade.exitPrice)],
          ["Stop all’apertura", formatPrice(trade.stopPrice)],
          ["Obiettivo all’apertura", trade.targetPrice === undefined ? "Nessuno" : formatPrice(trade.targetPrice)],
        ]} />
        <Facts level="h2" title="Risultato" rows={[
          [trade.closedAt === undefined ? "Realizzato finora" : "Netto", formatSignedUsd(trade.pnlUsd)],
          ["Commissioni, già incluse", formatUsd(trade.feesUsd)],
          ["Funding pagato, già incluso", formatUsd(trade.fundingUsd)],
          ["Chiusa per", trade.exitReason === undefined ? "–" : reasonLabel(trade.exitReason)],
        ]} />
      </div>
      <section aria-labelledby="executions" className="mt-10">
        <h2 id="executions" className="font-semibold">Esecuzioni</h2>
        <ol className="mt-3 divide-y divide-border border-y border-border text-sm tabular-nums">
          {trade.executions.map((execution) => (
            <li key={execution.id} className="flex flex-wrap justify-between gap-x-6 gap-y-1 py-2.5">
              <span><span className="font-medium">{kindLabel[execution.kind]}</span> · {reasonLabel(execution.reason)}</span>
              <span className="text-muted-foreground">
                {formatPrice(execution.quantity)} a {formatPrice(execution.price)} · commissione {formatUsd(execution.feeUsd)} · {formatDateTime(execution.at)}
              </span>
            </li>
          ))}
        </ol>
      </section>
      <Link to="/journal" search={{ botId, tradeId }} className="mt-10 inline-block underline underline-offset-4">Note del journal su questa operazione</Link>
    </>
  )
}
