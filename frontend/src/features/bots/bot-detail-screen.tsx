import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Pencil } from "lucide-react"
import type { Bot } from "@/api/generated/types.gen"
import { PageHeading } from "@/components/page-heading"
import { buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { formatDateTime, formatNumber, formatPercent, formatUsd } from "./format"
import { LoadFailure, Loading } from "./load-status"
import { botQuery } from "./queries"

export function BotDetailScreen({ scope, botId }: { scope: string; botId: string }) {
  const { data, error, refetch } = useQuery(botQuery(scope, botId))
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <Link to="/bots" className="mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4">Tutti i bot</Link>
      {data ? <BotDetail bot={data} /> : error ? <LoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
    </main>
  )
}

function BotDetail({ bot: { id, settings, updatedAt } }: { bot: Bot }) {
  const { strategy, risk } = settings
  return (
    <>
      <PageHeading title={settings.name}>
        <Link to="/bots/$botId/edit" params={{ botId: id }} className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4")}>
          <Pencil aria-hidden="true" />
          Modifica
        </Link>
      </PageHeading>
      <p className="mt-3 text-muted-foreground">
        Modificato il <time dateTime={updatedAt}>{formatDateTime(updatedAt)}</time>
      </p>
      <p className="mt-6 rounded-xl bg-secondary p-4 text-sm">
        La configurazione è salvata, ma il bot non è in funzione: non si può ancora avviare dal pannello.
      </p>
      <div className="mt-8 grid gap-x-12 gap-y-10 md:grid-cols-3">
        <Group title="Mercato" rows={[
          ["Simbolo", settings.market],
          ["Modalità", "Paper, operazioni simulate"],
          ["Capitale", formatUsd(settings.capitalUsd)],
        ]} />
        <Group title="Strategia EMA/ATR" rows={[
          ["Periodo di ingresso", strategy.entryTimeframe],
          ["Periodo del trend", strategy.trendTimeframe],
          ["Media veloce", formatNumber(strategy.fastPeriod)],
          ["Media lenta", formatNumber(strategy.slowPeriod)],
          ["Media del segnale", formatNumber(strategy.signalPeriod)],
          ["ATR", formatNumber(strategy.atrPeriod)],
          ["Stop", `${formatNumber(strategy.stopAtrMultiple)} × ATR`],
          ["Obiettivo", strategy.takeProfitR === undefined ? "Nessuno" : `${formatNumber(strategy.takeProfitR)} × rischio`],
        ]} />
        <Group title="Limiti di rischio" rows={[
          ["Rischio per operazione", formatPercent(risk.riskPerTrade)],
          ["Perdita massima giornaliera", formatPercent(risk.maxDailyLoss)],
          ["Drawdown massimo", formatPercent(risk.maxDrawdown)],
          ["Operazioni al giorno", formatNumber(risk.maxDailyTrades)],
          ["Leva", `${formatNumber(risk.leverage)}×`],
        ]} />
      </div>
      <Link to="/journal" search={{ botId: id }} className="mt-10 inline-block underline underline-offset-4">Note del journal su questo bot</Link>
    </>
  )
}

function Group({ title, rows }: { title: string; rows: [string, string][] }) {
  return (
    <section>
      <h2 className="font-semibold">{title}</h2>
      <dl className="mt-3 divide-y divide-border border-y border-border text-sm">
        {rows.map(([label, value]) => (
          <div key={label} className="flex justify-between gap-4 py-2.5">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="text-right font-medium tabular-nums">{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
