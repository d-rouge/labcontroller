import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Pencil } from "lucide-react"
import type { Bot, BotExchange, ExchangeAccountList } from "@/api/generated/types.gen"
import { PageHeading } from "@/components/page-heading"
import { buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { findAccount } from "@/features/exchange/model"
import { exchangeAccountsQuery } from "@/features/exchange/queries"
import { Facts, type Fact } from "./facts"
import { formatDateTime, formatNumber, formatPercent, formatUsd } from "./format"
import { LoadFailure, Loading } from "./load-status"
import { botQuery } from "./queries"
import { ResultsPanel } from "./results-panel"
import { RunPanel } from "./run-panel"

export function BotDetailScreen({ scope, botId, before }: { scope: string; botId: string; before?: number }) {
  const { data, error, refetch } = useQuery(botQuery(scope, botId))
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <Link to="/bots" className="mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4">Tutti i bot</Link>
      {data ? <BotDetail scope={scope} bot={data} before={before} /> : error ? <LoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
    </main>
  )
}

function exchangeFacts({ accountId, keyId }: BotExchange, accounts: ExchangeAccountList | undefined): Fact[] {
  const account = findAccount(accounts, accountId)
  const missing = accounts ? "Eliminato" : "–"
  return [
    ["Conto", account?.name ?? missing],
    ["Chiave", account?.keys.find((key) => key.keyId === keyId)?.label ?? (accounts ? "Eliminata" : "–")],
  ]
}

function BotDetail({ scope, bot, before }: { scope: string; bot: Bot; before?: number }) {
  const { id, settings, updatedAt } = bot
  const { strategy, risk } = settings
  const { data: accounts } = useQuery({ ...exchangeAccountsQuery(scope), enabled: settings.exchange !== undefined })
  return (
    <>
      <PageHeading title={settings.name}>
        <Link to="/bots/$botId/edit" params={{ botId: id }} className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4")}>
          <Pencil aria-hidden="true" />
          Modifica
        </Link>
      </PageHeading>
      <RunPanel scope={scope} bot={bot} />
      <ResultsPanel scope={scope} bot={bot} before={before} />
      <h2 className="mt-12 text-xl font-semibold">Configurazione</h2>
      <p className="mt-1 text-sm text-muted-foreground">
        Modificata il <time dateTime={updatedAt}>{formatDateTime(updatedAt)}</time>
      </p>
      <div className="mt-6 grid gap-x-12 gap-y-10 md:grid-cols-3">
        <Facts title="Mercato" rows={[
          ["Simbolo", settings.market],
          ["Modalità", settings.mode === "paper" ? "Paper, operazioni simulate" : "Testnet, denaro di prova"],
          ...(settings.exchange ? exchangeFacts(settings.exchange, accounts) : []),
          ["Capitale", formatUsd(settings.capitalUsd)],
        ]} />
        <Facts title="Strategia EMA/ATR" rows={[
          ["Periodo di ingresso", strategy.entryTimeframe],
          ["Periodo del trend", strategy.trendTimeframe],
          ["Media veloce", formatNumber(strategy.fastPeriod)],
          ["Media lenta", formatNumber(strategy.slowPeriod)],
          ["Media del segnale", formatNumber(strategy.signalPeriod)],
          ["ATR", formatNumber(strategy.atrPeriod)],
          ["Stop", `${formatNumber(strategy.stopAtrMultiple)} × ATR`],
          ["Obiettivo", strategy.takeProfitR === undefined ? "Nessuno" : `${formatNumber(strategy.takeProfitR)} × rischio`],
        ]} />
        <Facts title="Limiti di rischio" rows={[
          ["Rischio per operazione", formatPercent(risk.riskPerTrade)],
          ["Perdita massima giornaliera", formatPercent(risk.maxDailyLoss)],
          ["Drawdown massimo", formatPercent(risk.maxDrawdown)],
          ["Operazioni al giorno", formatNumber(risk.maxDailyTrades)],
          ["Leva", `${formatNumber(risk.leverage)}×`],
        ]} />
      </div>
      <div className="mt-10 flex flex-wrap gap-x-6 gap-y-3">
        <Link to="/analysis" search={{ mode: settings.mode, period: "all", botId: id }} className="underline underline-offset-4">Analisi di questo bot</Link>
        <Link to="/journal" search={{ botId: id }} className="underline underline-offset-4">Note del journal su questo bot</Link>
      </div>
    </>
  )
}
