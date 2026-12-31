import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Plus } from "lucide-react"
import type { BotRun } from "@/api/generated/types.gen"
import { PageHeading } from "@/components/page-heading"
import { buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { modes } from "@/features/portfolio/modes"
import { formatUsd } from "./format"
import { LoadFailure, Loading } from "./load-status"
import { botListQuery, botRunsQuery } from "./queries"
import { runStatus } from "./run-status"
import { StatusBadge } from "./status-badge"

export function BotListScreen({ scope, after }: { scope: string; after?: string }) {
  const { data, error, refetch } = useQuery(botListQuery(scope, after))
  const runs = useQuery(botRunsQuery(scope))
  // A bot that is missing from a complete answer was never started.
  const run = (botId: string): BotRun | undefined => runs.data && (
    runs.data.items.find((item) => item.botId === botId)
    ?? { botId, state: "neverStarted", desired: "stopped", responding: true, restarts: 0 }
  )
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <PageHeading title="Bot">
        <Link to="/bots/new" className={cn(buttonVariants(), "h-11 px-4")}>
          <Plus aria-hidden="true" />
          Nuovo bot
        </Link>
      </PageHeading>
      <div className="mt-8">
        {data ? (
          <>
            {data.items.length === 0 ? (
              <p className="rounded-xl bg-card p-6 text-muted-foreground ring-1 ring-foreground/10">
                {after ? "Non ci sono altri bot." : "Non hai ancora creato nessun bot. Per cominciare creane uno in modalità paper, che simula le operazioni."}
              </p>
            ) : (
              <ul className="divide-y divide-border overflow-hidden rounded-xl bg-card ring-1 ring-foreground/10">
                {data.items.map(({ id, settings }) => (
                  <li key={id} className="relative grid gap-x-6 gap-y-1 px-5 py-4 hover:bg-muted/50 sm:grid-cols-[1fr_11rem_10rem] sm:items-center">
                    <div className="min-w-0">
                      <Link to="/bots/$botId" params={{ botId: id }}
                        className="font-medium wrap-anywhere outline-none after:absolute after:inset-0 after:rounded-lg focus-visible:after:ring-3 focus-visible:after:ring-ring focus-visible:after:ring-inset">
                        {settings.name}
                      </Link>
                      <p className="text-sm text-muted-foreground">
                        {settings.market} · {modes[settings.mode].label} · {settings.strategy.entryTimeframe} su {settings.strategy.trendTimeframe}
                      </p>
                    </div>
                    <StatusBadge status={runStatus(run(id), runs.error)} />
                    <p className="text-sm tabular-nums sm:text-right">
                      <span className="text-muted-foreground">Capitale </span>{formatUsd(settings.capitalUsd)}
                    </p>
                  </li>
                ))}
              </ul>
            )}
            {(after || data.next) && (
              <nav aria-label="Pagine dei bot" className="mt-5 flex gap-6 text-sm">
                {after && <Link to="/bots" className="underline underline-offset-4">Torna ai primi</Link>}
                {data.next && <Link to="/bots" search={{ after: data.next }} className="underline underline-offset-4">Pagina successiva</Link>}
              </nav>
            )}
          </>
        ) : error ? <LoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
      </div>
    </main>
  )
}
