import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Plus } from "lucide-react"
import { useState } from "react"
import type { Backtest } from "@/api/generated/types.gen"
import { Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { buttonVariants } from "@/components/ui/button"
import { StatusBadge } from "@/features/bots/status-badge"
import { signedPercent } from "@/features/portfolio/values"
import { cn } from "@/lib/utils"
import { BacktestLoadFailure } from "./load-failure"
import { backtestListQuery } from "./queries"
import { compareLimit } from "./search"
import { backtestStatus, formatPeriod, strategies } from "./values"

export function BacktestListScreen({ scope, before }: { scope: string; before?: string }) {
  const { data, error, refetch } = useQuery(backtestListQuery(scope, before))
  // Kept across pages, so backtests of different pages can be compared.
  const [chosen, setChosen] = useState<string[]>([])
  const toggle = (id: string) => setChosen((ids) => ids.includes(id) ? ids.filter((other) => other !== id) : [...ids, id])
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <PageHeading title="Backtest">
        <Link to="/backtests/new" className={cn(buttonVariants(), "h-11 px-4")}>
          <Plus aria-hidden="true" />
          Nuovo backtest
        </Link>
      </PageHeading>
      <div className="mt-8">
        {error ? <BacktestLoadFailure error={error} retry={() => void refetch()} /> : !data ? <Loading /> : (
          <>
            {data.items.length === 0 ? (
              <p className="rounded-xl bg-card p-6 text-muted-foreground ring-1 ring-foreground/10">
                {before ? "Non ci sono altri backtest." : "Non hai ancora fatto nessun backtest. Il primo scarica anche i dati di mercato, quindi richiede qualche minuto in più."}
              </p>
            ) : (
              <>
                <Comparison chosen={chosen} clear={() => setChosen([])} />
                <ul className="divide-y divide-border overflow-hidden rounded-xl bg-card ring-1 ring-foreground/10">
                  {data.items.map((backtest) => (
                    <Row key={backtest.backtestId} backtest={backtest} chosen={chosen.includes(backtest.backtestId)}
                      full={chosen.length >= compareLimit} toggle={() => toggle(backtest.backtestId)} />
                  ))}
                </ul>
              </>
            )}
            {(before || data.next) && (
              <nav aria-label="Pagine dei backtest" className="mt-5 flex gap-6 text-sm">
                {before && <Link to="/backtests" className="underline underline-offset-4">Torna ai più recenti</Link>}
                {data.next && <Link to="/backtests" search={{ before: data.next }} className="underline underline-offset-4">Backtest precedenti</Link>}
              </nav>
            )}
          </>
        )}
      </div>
    </main>
  )
}

function Comparison({ chosen, clear }: { chosen: string[]; clear: () => void }) {
  return (
    <div className="mb-4 flex min-h-11 flex-wrap items-center gap-x-6 gap-y-2 text-sm">
      <p role="status" className="text-muted-foreground">
        {chosen.length === 0 ? `Per confrontarli, seleziona da 2 a ${compareLimit} backtest completati.`
          : chosen.length === 1 ? "1 selezionato: scegline almeno un altro." : `${chosen.length} selezionati.`}
      </p>
      {chosen.length > 1 && <Link to="/backtests/compare" search={{ ids: chosen }} className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4")}>Confronta</Link>}
      {chosen.length > 0 && <button type="button" onClick={clear} className="rounded-lg underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring">Deseleziona</button>}
    </div>
  )
}

function Row({ backtest, chosen, full, toggle }: { backtest: Backtest; chosen: boolean; full: boolean; toggle: () => void }) {
  const { backtestId, settings, state, summary } = backtest
  return (
    <li className="relative grid grid-cols-[1.25rem_1fr] gap-x-4 gap-y-1 px-5 py-4 hover:bg-muted/50 sm:grid-cols-[1.25rem_1fr_12rem_7rem] sm:items-center">
      <span className="relative z-10 flex size-6 items-center">
        {state === "completed" && (
          <input type="checkbox" checked={chosen} disabled={full && !chosen} onChange={toggle} aria-label={`Seleziona ${settings.name} per il confronto`}
            className="size-5 accent-primary outline-none focus-visible:ring-3 focus-visible:ring-ring" />
        )}
      </span>
      <div className="min-w-0">
        <Link to="/backtests/$backtestId" params={{ backtestId }}
          className="font-medium wrap-anywhere outline-none after:absolute after:inset-0 after:rounded-lg focus-visible:after:ring-3 focus-visible:after:ring-ring focus-visible:after:ring-inset">
          {settings.name}
        </Link>
        <p className="text-sm text-muted-foreground">{settings.market} · {strategies[settings.strategy.kind].name} · {formatPeriod(settings)}</p>
      </div>
      <div className="col-start-2 sm:col-start-auto"><StatusBadge status={backtestStatus(backtest)} /></div>
      <p className={cn("col-start-2 text-sm font-medium tabular-nums sm:col-start-auto sm:text-right", summary && summary.netReturn < 0 && "text-destructive")}>
        {summary && <><span className="sr-only">Risultato </span>{signedPercent(summary.netReturn)}</>}
      </p>
    </li>
  )
}
