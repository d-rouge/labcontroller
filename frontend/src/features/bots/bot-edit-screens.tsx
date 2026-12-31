import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { useState } from "react"
import type { Bot } from "@/api/generated/types.gen"
import { PageHeading } from "@/components/page-heading"
import { botValues } from "@/features/backtests/backtest-form-model"
import { BacktestLoadFailure } from "@/features/backtests/load-failure"
import { backtestQuery } from "@/features/backtests/queries"
import { BotForm } from "./bot-form"
import { LoadFailure, Loading } from "./load-status"
import { botQuery, botRunQuery } from "./queries"

const page = "mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14"
const back = "mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4"

function useShowBot() {
  const navigate = useNavigate()
  return ({ id }: Bot) => void navigate({ to: "/bots/$botId", params: { botId: id }, replace: true })
}

export function NewBotScreen({ scope, backtestId }: { scope: string; backtestId?: string }) {
  const showBot = useShowBot()
  return (
    <main className={page}>
      <Link to="/bots" className={back}>Tutti i bot</Link>
      <PageHeading title="Nuovo bot" />
      {backtestId ? <BotFromBacktest scope={scope} backtestId={backtestId} onSaved={showBot} /> : <BotForm scope={scope} onSaved={showBot} />}
    </main>
  )
}

function BotFromBacktest({ scope, backtestId, onSaved }: { scope: string; backtestId: string; onSaved: (bot: Bot) => void }) {
  const { data, error, refetch } = useQuery(backtestQuery(scope, backtestId))
  if (!data) return <div className="mt-8">{error ? <BacktestLoadFailure error={error} retry={() => void refetch()} /> : <Loading />}</div>
  const values = botValues(data.settings)
  return (
    <>
      <p className="mt-3 max-w-2xl text-muted-foreground">
        {values ? `I valori vengono dal backtest “${data.settings.name}”. Puoi cambiarli prima di creare il bot.`
          : "La strategia di questo backtest non può diventare un bot. Qui trovi i valori iniziali di un bot EMA/ATR."}
      </p>
      <BotForm key={backtestId} scope={scope} initial={values} onSaved={onSaved} />
    </>
  )
}

export function EditBotScreen({ scope, botId }: { scope: string; botId: string }) {
  const { data, error, refetch } = useQuery({ ...botQuery(scope, botId), staleTime: "static" })
  return (
    <main className={page}>
      <Link to="/bots/$botId" params={{ botId }} className={back}>Torna al bot</Link>
      {data ? <EditBot key={data.id} scope={scope} loaded={data} failed={error !== null} reload={async () => (await refetch()).data} />
        : error ? <LoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
    </main>
  )
}

// Keeps the version the user started from, so a refresh in the background neither changes the form nor hides a conflict.
function EditBot({ scope, loaded, failed, reload }: { scope: string; loaded: Bot; failed: boolean; reload: () => Promise<Bot | undefined> }) {
  const [bot, setBot] = useState(loaded)
  const { data: run } = useQuery(botRunQuery(scope, bot.id))
  const showBot = useShowBot()
  async function restart() {
    const current = await reload()
    if (current) setBot(current)
  }
  return (
    <>
      <PageHeading title={`Modifica ${bot.settings.name}`} />
      {run && run.state !== "neverStarted" && (
        <p className="mt-6 max-w-prose rounded-xl bg-secondary p-4 text-sm">
          Le modifiche valgono dal prossimo avvio. Non cambiare modalità, conto, mercato o capitale: questo bot è già stato avviato e con valori diversi non può ripartire. Per quelli crea un nuovo bot.
        </p>
      )}
      <BotForm key={bot.revision} scope={scope} bot={bot} onSaved={showBot} onReload={() => void restart()} />
      {failed && <p role="alert" className="mt-4 text-sm text-destructive">Non è stato possibile caricare la versione attuale. Riprova tra poco.</p>}
    </>
  )
}
