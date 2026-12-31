import { useStore, revalidateLogic, useForm } from "@tanstack/react-form"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { useEffect, useId, useMemo, useRef, useState } from "react"
import type { Bot, BotMode, ExchangeAccountList } from "@/api/generated/types.gen"
import { zBotMode } from "@/api/generated/zod.gen"
import { HTTPError, NetworkError } from "@/api/http"
import { FormField } from "@/components/form-field"
import { Button } from "@/components/ui/button"
import { NativeSelect } from "@/components/ui/native-select"
import { useSessionActivity } from "@/features/auth/use-session-activity"
import { findAccount } from "@/features/exchange/model"
import { exchangeAccountsQuery } from "@/features/exchange/queries"
import { modes } from "@/features/portfolio/modes"
import { botFormSchemaFor, botFormValues, botSettings, newBotValues, type BotFormValues } from "./bot-form-model"
import { botQuery, marketsQuery, saveBot } from "./queries"
import { emaAtrGroup, FieldSet, leverageHint, riskGroup, SettingField, type FieldSpec } from "./settings-fields"

type Spec = FieldSpec<keyof BotFormValues>

const nameSpec: Spec = { name: "name", label: "Nome", kind: "text" }
const marketSpec: Spec = { name: "market", label: "Mercato", hint: "Per esempio BTC", kind: "text" }
const link = "underline underline-offset-4"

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

function accountHint(accounts: ExchangeAccountList | undefined, failed: boolean) {
  if (failed) return "I conti non sono disponibili ora. Riprova tra poco."
  if (accounts?.enabled === false) return "Il controller non è ancora configurato per i bot su exchange."
  if (accounts?.items.length === 0) {
    return <>Non hai ancora un conto. <Link to="/exchange-accounts" className={link}>Registralo nella pagina Conti</Link></>
  }
}

export function BotForm({ scope, bot, initial = newBotValues, onSaved, onReload }: {
  scope: string
  bot?: Bot
  /** Starting values of a new bot. */
  initial?: BotFormValues
  onSaved: (bot: Bot) => void
  onReload?: () => void
}) {
  const client = useQueryClient()
  const extendSession = useSessionActivity()
  const element = useRef<HTMLFormElement>(null)
  const request = useRef<AbortController>(null)
  useEffect(() => () => request.current?.abort(), [])

  // The queries need the mode before the form exists, so it is kept here too.
  const [mode, setMode] = useState<BotMode>(bot?.settings.mode ?? "paper")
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
    defaultValues: bot ? botFormValues(bot.settings) : initial,
    validationLogic: revalidateLogic(),
    validators: { onDynamic: schema },
    onSubmit: ({ value }) => save.mutate(value),
  })
  const market = useStore(form.store, (state) => state.values.market)
  const account = findAccount(accounts, useStore(form.store, (state) => state.values.accountId))
  const conflict = save.error instanceof HTTPError && save.error.status === 409

  async function submit() {
    if (save.isPending) return
    await form.handleSubmit()
    element.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus()
  }

  const fields = (specs: Spec[]) => specs.map((spec) => (
    <form.Field key={spec.name} name={spec.name}>
      {(field) => (
        <SettingField field={field} list={spec.name === "market" ? marketList : undefined}
          spec={spec.name === "leverage" ? { ...spec, hint: leverageHint(markets, marketsError !== null, market, modes[mode].venue) } : spec} />
      )}
    </form.Field>
  ))

  return (
    <form ref={element} noValidate aria-busy={save.isPending} className="mt-8 space-y-10" onInput={extendSession}
      onSubmit={(event) => { event.preventDefault(); void submit() }}>
      <FieldSet title="Bot e mercato" disabled={save.isPending}
        hint="In paper il bot simula le operazioni sui prezzi reali. In testnet invia ordini a un exchange di prova, con denaro di prova.">
        {fields([nameSpec])}
        <form.Field name="mode">
          {(field) => (
            <FormField label="Modalità" hint={modes[mode].description}>
              {(control) => (
                <NativeSelect {...control} name={field.name} value={field.state.value} onBlur={field.handleBlur} className="bg-card"
                  onChange={(event) => { field.handleChange(event.target.value); setMode(zBotMode.parse(event.target.value)) }}>
                  {zBotMode.options.map((option) => <option key={option} value={option}>{modes[option].label}</option>)}
                </NativeSelect>
              )}
            </FormField>
          )}
        </form.Field>
        {mode === "testnet" && (
          <>
            <form.Field name="accountId">
              {(field) => (
                <FormField label="Conto" hint={accountHint(accounts, accountsError !== null)} error={field.state.meta.errors[0]?.message}>
                  {(control) => (
                    <NativeSelect {...control} name={field.name} required value={account?.accountId ?? ""} onBlur={field.handleBlur} className="bg-card"
                      onChange={(event) => { field.handleChange(event.target.value); form.setFieldValue("keyId", "") }}>
                      <option value="">Scegli un conto</option>
                      {accounts?.items.map(({ accountId, name }) => <option key={accountId} value={accountId}>{name}</option>)}
                    </NativeSelect>
                  )}
                </FormField>
              )}
            </form.Field>
            <form.Field name="keyId">
              {(field) => (
                <FormField label="Chiave" error={field.state.meta.errors[0]?.message} hint={account?.keys.length === 0
                  ? <>Questo conto non ha chiavi. <Link to="/exchange-accounts" className={link}>Aggiungine una nella pagina Conti</Link></>
                  : "Una diversa per ogni bot"}>
                  {(control) => (
                    <NativeSelect {...control} name={field.name} required onBlur={field.handleBlur} className="bg-card"
                      value={account?.keys.some(({ keyId }) => keyId === field.state.value) ? field.state.value : ""}
                      onChange={(event) => field.handleChange(event.target.value)}>
                      <option value="">Scegli una chiave</option>
                      {account?.keys.map(({ keyId, label, usedByBot }) => (
                        <option key={keyId} value={keyId}>{label}{usedByBot && usedByBot !== bot?.id && " (in uso da un altro bot)"}</option>
                      ))}
                    </NativeSelect>
                  )}
                </FormField>
              )}
            </form.Field>
          </>
        )}
        {fields([marketSpec, { name: "capitalUsd", label: mode === "paper" ? "Capitale simulato (USD)" : "Capitale assegnato al bot (USD)" }])}
      </FieldSet>
      <FieldSet title={emaAtrGroup.title} hint={emaAtrGroup.hint} disabled={save.isPending}>{fields(emaAtrGroup.fields)}</FieldSet>
      <FieldSet title={riskGroup.title} hint={riskGroup.hint} disabled={save.isPending}>{fields(riskGroup.fields)}</FieldSet>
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
