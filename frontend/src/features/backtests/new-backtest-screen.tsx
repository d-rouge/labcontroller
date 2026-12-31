import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { useState } from "react"
import { Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { LoadFailure as BotLoadFailure } from "@/features/bots/load-status"
import { botQuery } from "@/features/bots/queries"
import { fromBacktest, fromBot, newBacktestValues, type BacktestFormValues } from "./backtest-form-model"
import { BacktestForm } from "./backtest-form"
import { BacktestLoadFailure } from "./load-failure"
import { backtestQuery } from "./queries"
import type { SourceSearch } from "./search"

export function NewBacktestScreen({ scope, source }: { scope: string; source: SourceSearch }) {
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <Link to="/backtests" className="mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4">Tutti i backtest</Link>
      <PageHeading title="Nuovo backtest" />
      <p className="mt-3 max-w-2xl text-muted-foreground">
        Prova una strategia sui prezzi del passato, senza usare denaro. I risultati passati non garantiscono quelli futuri.
      </p>
      {source.backtestId ? <FromBacktest scope={scope} backtestId={source.backtestId} />
        : source.botId ? <FromBot scope={scope} botId={source.botId} />
        : <Form scope={scope} values={newBacktestValues} />}
    </main>
  )
}

function FromBacktest({ scope, backtestId }: { scope: string; backtestId: string }) {
  const { data, error, refetch } = useQuery(backtestQuery(scope, backtestId))
  if (data) return <Form key={backtestId} scope={scope} values={() => fromBacktest(data.settings)} />
  return <div className="mt-8">{error ? <BacktestLoadFailure error={error} retry={() => void refetch()} /> : <Loading />}</div>
}

function FromBot({ scope, botId }: { scope: string; botId: string }) {
  const { data, error, refetch } = useQuery(botQuery(scope, botId))
  if (data) return <Form key={botId} scope={scope} values={() => fromBot(data.settings)} />
  return <div className="mt-8">{error ? <BotLoadFailure error={error} retry={() => void refetch()} /> : <Loading />}</div>
}

// Keeps the first values, so a refresh in the background does not change the form.
function Form({ scope, values }: { scope: string; values: () => BacktestFormValues }) {
  const [initial] = useState(values)
  const navigate = useNavigate()
  return (
    <BacktestForm scope={scope} initial={initial}
      onCreated={({ backtestId }) => void navigate({ to: "/backtests/$backtestId", params: { backtestId }, replace: true })} />
  )
}
