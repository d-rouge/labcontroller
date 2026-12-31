import { useStore, revalidateLogic, useForm } from "@tanstack/react-form"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from "react"
import type { Bot, BotMode } from "@/api/generated/types.gen"
import { zBotMode } from "@/api/generated/zod.gen"
import { HTTPError, NetworkError } from "@/api/http"
import { FormField } from "@/components/form-field"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { NativeSelect } from "@/components/ui/native-select"
import { useSessionActivity } from "@/features/auth/use-session-activity"
import { findAccount } from "@/features/exchange/model"
import { exchangeAccountsQuery } from "@/features/exchange/queries"
import { modes } from "@/features/portfolio/modes"
import { botFormSchemaFor, botFormValues, findMarket, botSettings, newBotValues, timeframes, type BotFormValues } from "./bot-form-model"
import { botQuery, marketsQuery, saveBot } from "./queries"

type Field = { name: keyof BotFormValues; label: string; hint?: string; kind?: "text" | "timeframe" | "mode" | "account" | "key" }

const groups: { title: string; hint: string; fields: Field[] }[] = [
  {
    title: "Bot e mercato",
    hint: "In paper il bot simula le operazioni sui prezzi reali. In testnet invia ordini a un exchange di prova, con denaro di prova.",
    fields: [
      { name: "name", label: "Nome", kind: "text" },
      { name: "mode", label: "Modalità", kind: "mode" },
      { name: "accountId", label: "Conto", kind: "account" },
      { name: "keyId", label: "Chiave", hint: "Una diversa per ogni bot", kind: "key" },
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

  // The form does not exist yet when the queries need the mode, so the mode is kept here too.
  const [mode, setMode] = useState<BotMode>(bot?.settings.mode ?? newBotValues.mode)
  const { venue: venueName } = modes[mode]
  const { data: markets, error: marketsError } = useQuery(marketsQuery(scope, mode))
  const { data: accounts, error: accountsError } = useQuery({ ...exchangeAccountsQuery(scope), enabled: mode === "testnet" })
  const schema = useMemo(() => botFormSchemaFor(markets, accounts), [markets, accounts])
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
  const account = findAccount(accounts, useStore(form.store, (state) => state.values.accountId))
  const accountHint = accountsError ? "I conti non sono disponibili ora. Riprova tra poco."
    : accounts && !accounts.enabled ? "Il controller non è ancora configurato per i bot su exchange."
    : accounts?.items.length === 0 ? <>Non hai ancora un conto. <Link to="/exchange-accounts" className="underline underline-offset-4">Registralo nella pagina Conti</Link></>
    : undefined
  const leverageHint = venue ? `Al massimo ${venue.maxLeverage} per ${venue.market} su ${venueName}`
    : marketsError ? `Il massimo di ${venueName} non è disponibile ora. Sarà controllato all’avvio`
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
            {group.fields.filter(({ kind }) => mode === "testnet" || (kind !== "account" && kind !== "key")).map(({ name, label, hint, kind }) => (
              <form.Field key={name} name={name}>
                {(field) => {
                  const shared = {
                    name, value: field.state.value, onBlur: field.handleBlur, required: name !== "takeProfitR",
                    onChange: (event: { target: { value: string } }) => field.handleChange(event.target.value),
                  }
                  const hints: Partial<Record<keyof BotFormValues, ReactNode>> = {
                    leverage: leverageHint,
                    mode: modes[mode].description,
                    accountId: accountHint,
                    ...(account?.keys.length === 0 ? { keyId: <>Questo conto non ha chiavi. <Link to="/exchange-accounts" className="underline underline-offset-4">Aggiungine una nella pagina Conti</Link></> } : {}),
                  }
                  return (
                    <FormField label={name === "capitalUsd" && mode !== "paper" ? "Capitale assegnato al bot (USD)" : label} hint={hints[name] ?? hint} error={field.state.meta.errors[0]?.message}>
                      {(control) => kind === "timeframe" ? (
                        <NativeSelect {...control} {...shared} className="bg-card">
                          {timeframes.map((timeframe) => <option key={timeframe}>{timeframe}</option>)}
                        </NativeSelect>
                      ) : kind === "mode" ? (
                        <NativeSelect {...control} {...shared} className="bg-card" onChange={(event) => {
                          const chosen = zBotMode.parse(event.target.value)
                          form.setFieldValue("mode", chosen)
                          setMode(chosen)
                        }}>
                          {zBotMode.options.map((option) => <option key={option} value={option}>{modes[option].label}</option>)}
                        </NativeSelect>
                      ) : kind === "account" ? (
                        <NativeSelect {...control} {...shared} value={account?.accountId ?? ""} className="bg-card" onChange={(event) => {
                          field.handleChange(event.target.value)
                          form.setFieldValue("keyId", "")
                        }}>
                          <option value="">Scegli un conto</option>
                          {accounts?.items.map(({ accountId, name: accountName }) => <option key={accountId} value={accountId}>{accountName}</option>)}
                        </NativeSelect>
                      ) : kind === "key" ? (
                        <NativeSelect {...control} {...shared} value={account?.keys.some((key) => key.keyId === field.state.value) ? field.state.value : ""} className="bg-card">
                          <option value="">Scegli una chiave</option>
                          {account?.keys.map((key) => (
                            <option key={key.keyId} value={key.keyId}>
                              {key.label}{key.usedByBot && key.usedByBot !== bot?.id && " (in uso da un altro bot)"}
                            </option>
                          ))}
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
