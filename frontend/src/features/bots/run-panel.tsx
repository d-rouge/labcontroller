import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Pause, Play, Power } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import type { Bot, BotMode } from "@/api/generated/types.gen"
import { Button } from "@/components/ui/button"
import { formatDateTime } from "./format"
import { botQuery, botResultsQuery, botRunQuery, sendCommand, type BotCommand } from "./queries"
import { availableCommands, commandError, runStatus } from "./run-status"
import { StatusBadge } from "./status-badge"

const commands = {
  start: { label: "Avvia", icon: Play, variant: "default" },
  resume: { label: "Riprendi", icon: Play, variant: "default" },
  pause: { label: "Pausa", icon: Pause, variant: "outline" },
  stop: { label: "Spegni", icon: Power, variant: "outline" },
} as const

export function RunPanel({ scope, bot }: { scope: string; bot: Bot }) {
  const { mode } = bot.settings
  const client = useQueryClient()
  const { data: run, error } = useQuery(botRunQuery(scope, bot.id))
  const started = run !== undefined && run.state !== "neverStarted"
  const { data: results } = useQuery({ ...botResultsQuery(scope, bot.id), enabled: started })
  const [confirming, setConfirming] = useState(false)
  const summary = useRef<HTMLDivElement>(null)
  const request = useRef<AbortController>(null)
  useEffect(() => () => request.current?.abort(), [])

  const command = useMutation({
    mutationFn: async (name: BotCommand) => {
      request.current = new AbortController()
      // A read that started before the command would bring back the previous state.
      await client.cancelQueries({ queryKey: botRunQuery(scope, bot.id).queryKey })
      return sendCommand(name, bot.id, bot.revision, request.current.signal)
    },
    meta: { sessionScope: scope },
    onSuccess: (current) => {
      client.setQueryData(botRunQuery(scope, bot.id).queryKey, current)
      // The button that was pressed goes away.
      summary.current?.focus()
    },
    onError: () => {
      void client.invalidateQueries({ queryKey: botRunQuery(scope, bot.id).queryKey })
      void client.invalidateQueries({ queryKey: botQuery(scope, bot.id).queryKey })
    },
    onSettled: () => setConfirming(false),
  })

  const status = runStatus(run, error)
  const available = run && !error ? availableCommands(run) : []
  const active = available.includes("stop")

  function press(name: BotCommand) {
    if (name === "stop" && results?.position) setConfirming(true)
    else command.mutate(name)
  }

  return (
    <section aria-label="Stato" className="mt-8 rounded-xl bg-card p-5 ring-1 ring-foreground/10 md:p-6">
      <div className="flex flex-wrap items-center justify-between gap-x-8 gap-y-4">
        <div ref={summary} tabIndex={-1} role="status" className="min-w-0 outline-none">
          <StatusBadge status={status} />
          {status.detail && <p className="mt-1 max-w-prose text-sm text-muted-foreground">{status.detail}</p>}
        </div>
        {!confirming && (
          <div className="flex flex-wrap gap-3">
            {available.map((name) => {
              const { label, icon: Icon, variant } = commands[name]
              return (
                <Button key={name} type="button" variant={variant} className="h-11 px-4" disabled={command.isPending} onClick={() => press(name)}>
                  <Icon aria-hidden="true" />
                  {label}
                </Button>
              )
            })}
          </div>
        )}
      </div>
      {confirming && <ConfirmStop mode={mode} pending={command.isPending} confirm={() => command.mutate("stop")} cancel={() => { setConfirming(false); summary.current?.focus() }} />}
      {command.isError && <p role="alert" className="mt-4 text-sm text-destructive">{commandError(command.error)}</p>}
      {active && run?.revision !== bot.revision && (
        <p className="mt-4 text-sm">Il bot lavora ancora con la configurazione precedente. Quella salvata varrà dal prossimo avvio.</p>
      )}
      {run && !error && (
        <p className="mt-4 text-sm text-muted-foreground">
          {active
            ? <>
                <strong className="font-medium text-foreground">Pausa</strong> blocca i nuovi ingressi e il bot continua a gestire la posizione aperta.{" "}
                <strong className="font-medium text-foreground">Spegni</strong> ferma il bot del tutto.
              </>
            : mode === "paper"
              ? "Una volta avviato, il bot simula le operazioni sui prezzi reali di Lighter, senza usare denaro."
              : "Il bot invia ordini a Hyperliquid testnet, con denaro di prova. Al primo avvio resta in pausa: controlla che sia tutto a posto, poi premi Riprendi."}
        </p>
      )}
      {run && started && <RunFacts startedAt={run.startedAt} lastSeenAt={run.lastSeenAt} restarts={run.restarts} lastError={run.lastError} />}
    </section>
  )
}

function RunFacts({ startedAt, lastSeenAt, restarts, lastError }: {
  startedAt?: string
  lastSeenAt?: string
  restarts: number
  lastError?: string
}) {
  const facts = [
    startedAt && ["Avviato", formatDateTime(startedAt)],
    lastSeenAt && ["Ultimo segnale", formatDateTime(lastSeenAt)],
    restarts > 0 && ["Riavvii automatici", String(restarts)],
    lastError && ["Ultimo errore", lastError],
  ].filter((fact) => fact !== undefined && fact !== false && fact !== "")
  if (facts.length === 0) return null
  return (
    <dl className="mt-4 flex flex-wrap gap-x-8 gap-y-2 border-t border-border pt-4 text-sm">
      {facts.map(([label, value]) => (
        <div key={label} className="flex min-w-0 gap-2">
          <dt className="shrink-0 text-muted-foreground">{label}</dt>
          <dd className="min-w-0 wrap-anywhere">{value}</dd>
        </div>
      ))}
    </dl>
  )
}

// The button that opened the question is gone, so the question takes the focus.
function focusOnMount(question: HTMLElement | null) {
  question?.focus()
}

function ConfirmStop({ mode, pending, confirm, cancel }: { mode: BotMode; pending: boolean; confirm: () => void; cancel: () => void }) {
  return (
    <div role="group" aria-labelledby="stop-question" className="mt-5 space-y-4 border-t border-border pt-5">
      <p id="stop-question" ref={focusOnMount} tabIndex={-1} className="max-w-prose font-medium outline-none">
        {mode === "paper"
          ? "Il bot ha una posizione simulata aperta. Se lo spegni, nessuno la gestisce fino al prossimo avvio, nemmeno lo stop."
          : "Il bot ha una posizione aperta sull’exchange. Se lo spegni, la posizione resta aperta con il suo stop, ma nessuno la controlla fino al prossimo avvio. Per non aprirne altre basta la pausa."}
      </p>
      <div className="flex flex-wrap gap-3">
        <Button type="button" variant="destructive" className="h-11 px-4" disabled={pending} onClick={confirm}>Spegni comunque</Button>
        <Button type="button" variant="outline" className="h-11 px-4" disabled={pending} onClick={cancel}>Annulla</Button>
      </div>
    </div>
  )
}
