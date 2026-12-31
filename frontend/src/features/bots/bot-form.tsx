import { useStore, revalidateLogic, useForm } from "@tanstack/react-form"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useEffect, useId, useMemo, useRef } from "react"
import type { Bot } from "@/api/generated/types.gen"
import { HTTPError, NetworkError } from "@/api/http"
import { FormField } from "@/components/form-field"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { NativeSelect } from "@/components/ui/native-select"
import { useSessionActivity } from "@/features/auth/use-session-activity"
import { botFormSchemaFor, botFormValues, findMarket, botSettings, newBotValues, timeframes, type BotFormValues } from "./bot-form-model"
import { botQuery, marketsQuery, saveBot } from "./queries"

type Field = { name: keyof BotFormValues; label: string; hint?: string; kind?: "text" | "timeframe" }

const groups: { title: string; hint: string; fields: Field[] }[] = [
  {
    title: "Bot e mercato",
    hint: "Il bot lavora in modalità paper: simula le operazioni sui prezzi reali, senza usare denaro.",
    fields: [
      { name: "name", label: "Nome", kind: "text" },
      { name: "market", label: "Mercato", hint: "Per esempio BTC", kind: "text" },
      { name: "capitalUsd", label: "Capitale simulato (USD)" },
    ],
  },
  {
    title: "Strategia EMA/ATR",
    hint: "Segue il trend sul periodo più lungo ed entra sui ritracciamenti del periodo più breve.",
    fields: [
      { name: "entryTimeframe", label: "Periodo di ingresso", kind: "timeframe" },
      { name: "trendTimeframe", label: "Periodo del trend", kind: "timeframe" },
      { name: "fastPeriod", label: "Media veloce (candele)" },
      { name: "slowPeriod", label: "Media lenta (candele)" },
      { name: "signalPeriod", label: "Media del segnale (candele)" },
      { name: "atrPeriod", label: "ATR (candele)" },
      { name: "stopAtrMultiple", label: "Stop (multiplo dell’ATR)" },
      { name: "takeProfitR", label: "Obiettivo (multiplo del rischio)", hint: "Lascia vuoto per non averne uno" },
    ],
  },
  {
    title: "Limiti di rischio",
    hint: "Le percentuali si riferiscono al capitale. Il giorno segue l’ora UTC.",
    fields: [
      { name: "riskPerTrade", label: "Rischio per operazione (%)" },
      { name: "maxDailyLoss", label: "Perdita massima giornaliera (%)" },
      { name: "maxDrawdown", label: "Drawdown massimo (%)", hint: "Calo dal saldo più alto" },
      { name: "maxDailyTrades", label: "Operazioni al giorno" },
      { name: "leverage", label: "Leva" },
    ],
  },
]

function saveError(error: unknown, creating: boolean) {
  if (error instanceof HTTPError) {
    if (error.status === 400) return "Il server ha rifiutato la configurazione. Controlla i valori inseriti."
    if (error.status === 403) return "Il tuo account non può gestire bot."
    if (error.status === 404) return "Questo bot non esiste o appartiene a un altro utente."
  }
  if (creating && !(error instanceof HTTPError && error.status < 500)) {
    return "Il server non ha confermato la creazione. Prima di riprovare controlla l’elenco: il bot potrebbe essere già stato creato."
  }
  if (error instanceof NetworkError) return "Impossibile raggiungere il server. Controlla la connessione."
  return "Salvataggio non riuscito. Riprova tra poco."
}

export function BotForm({ scope, bot, onSaved, onReload }: {
  scope: string
  bot?: Bot
  onSaved: (bot: Bot) => void
  onReload?: () => void
}) {
  const client = useQueryClient()
  const extendSession = useSessionActivity()
  const element = useRef<HTMLFormElement>(null)
  const request = useRef<AbortController>(null)
  useEffect(() => () => request.current?.abort(), [])

  const { data: markets, error: marketsError } = useQuery(marketsQuery(scope))
  const schema = useMemo(() => botFormSchemaFor(markets), [markets])
  const marketList = useId()

  const save = useMutation({
    mutationFn: (values: BotFormValues) => {
      request.current = new AbortController()
      return saveBot(botSettings(values), bot, request.current.signal)
    },
    meta: { sessionScope: scope },
    onSuccess: (saved) => {
      client.setQueryData(botQuery(scope, saved.id).queryKey, saved)
      void client.invalidateQueries({ queryKey: ["bots", scope, "list"] })
      onSaved(saved)
    },
  })
  const form = useForm({
    defaultValues: bot ? botFormValues(bot.settings) : newBotValues,
    validationLogic: revalidateLogic(),
    validators: { onDynamic: schema },
    onSubmit: ({ value }) => save.mutate(value),
  })
  const market = useStore(form.store, (state) => state.values.market)
  const venue = findMarket(markets, market)
  const leverageHint = venue ? `Al massimo ${venue.maxLeverage} per ${venue.market} su Lighter`
    : marketsError ? "Il massimo di Lighter non è disponibile ora. Sarà controllato all’avvio"
    : "Il massimo dipende dal mercato"
  const conflict = save.error instanceof HTTPError && save.error.status === 409

  async function submit() {
    if (save.isPending) return
    await form.handleSubmit()
    element.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus()
  }

  return (
    <form ref={element} noValidate aria-busy={save.isPending} className="mt-8 space-y-10" onInput={extendSession}
      onSubmit={(event) => { event.preventDefault(); void submit() }}>
      {groups.map((group) => (
        <fieldset key={group.title} disabled={save.isPending} className="min-w-0 border-t border-border pt-6">
          <legend className="float-left text-lg font-semibold">{group.title}</legend>
          <p className="clear-both pt-1 text-sm text-muted-foreground">{group.hint}</p>
          <div className="mt-5 grid items-start gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {group.fields.map(({ name, label, hint, kind }) => (
              <form.Field key={name} name={name}>
                {(field) => {
                  const shared = {
                    name, value: field.state.value, onBlur: field.handleBlur, required: name !== "takeProfitR",
                    onChange: (event: { target: { value: string } }) => field.handleChange(event.target.value),
                  }
                  return (
                    <FormField label={label} hint={name === "leverage" ? leverageHint : hint} error={field.state.meta.errors[0]?.message}>
                      {(control) => kind === "timeframe" ? (
                        <NativeSelect {...control} {...shared} className="bg-card">
                          {timeframes.map((timeframe) => <option key={timeframe}>{timeframe}</option>)}
                        </NativeSelect>
                      ) : (
                        <Input {...control} {...shared} type="text" inputMode={kind === "text" ? undefined : "decimal"}
                          autoComplete="off" list={name === "market" ? marketList : undefined} spellCheck={false} className="h-11 bg-card px-3" />
                      )}
                    </FormField>
                  )
                }}
              </form.Field>
            ))}
          </div>
        </fieldset>
      ))}
      <datalist id={marketList}>{markets?.items.map((item) => <option key={item.market} value={item.market} />)}</datalist>
      {conflict ? (
        <div role="alert" className="space-y-3 rounded-lg border border-destructive/25 bg-card p-4 text-sm">
          <p>Il bot è cambiato dopo che hai aperto questa pagina. Il salvataggio è stato fermato per non sovrascrivere la versione attuale.</p>
          <Button type="button" variant="outline" className="h-10 px-4" onClick={onReload}>Scarta le mie modifiche e ricarica</Button>
        </div>
      ) : save.isError && (
        <p role="alert" className="rounded-lg border border-destructive/25 bg-card p-4 text-sm text-destructive">
          {saveError(save.error, bot === undefined)}
        </p>
      )}
      <Button type="submit" disabled={save.isPending} className="h-11 px-5">
        {save.isPending ? "Salvataggio…" : bot ? "Salva modifiche" : "Crea bot"}
      </Button>
    </form>
  )
}
