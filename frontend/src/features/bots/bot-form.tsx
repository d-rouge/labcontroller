import { useStore, revalidateLogic, useForm } from "@tanstack/react-form"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useEffect, useId, useMemo, useRef } from "react"
import type { Bot } from "@/api/generated/types.gen"
import { HTTPError, NetworkError } from "@/api/http"
import { Button } from "@/components/ui/button"
import { useSessionActivity } from "@/features/auth/use-session-activity"
import { botFormSchemaFor, botFormValues, botSettings, newBotValues, type BotFormValues } from "./bot-form-model"
import { botQuery, marketsQuery, saveBot } from "./queries"
import { emaAtrGroup, FieldSet, leverageHint, riskGroup, SettingField, type FieldGroup } from "./settings-fields"

const groups: FieldGroup<keyof BotFormValues>[] = [
  {
    title: "Bot e mercato",
    hint: "Il bot lavora in modalità paper: simula le operazioni sui prezzi reali, senza usare denaro.",
    fields: [
      { name: "name", label: "Nome", kind: "text" },
      { name: "market", label: "Mercato", hint: "Per esempio BTC", kind: "text" },
      { name: "capitalUsd", label: "Capitale simulato (USD)" },
    ],
  },
  emaAtrGroup,
  riskGroup,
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
    defaultValues: bot ? botFormValues(bot.settings) : initial,
    validationLogic: revalidateLogic(),
    validators: { onDynamic: schema },
    onSubmit: ({ value }) => save.mutate(value),
  })
  const market = useStore(form.store, (state) => state.values.market)
  const conflict = save.error instanceof HTTPError && save.error.status === 409

  async function submit() {
    if (save.isPending) return
    await form.handleSubmit()
    element.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus()
  }

  return (
    <form ref={element} noValidate aria-busy={save.isPending} className="mt-8 space-y-10" onInput={extendSession}
      onSubmit={(event) => { event.preventDefault(); void submit() }}>
      {groups.map(({ title, hint, fields }) => (
        <FieldSet key={title} title={title} hint={hint} disabled={save.isPending}>
          {fields.map((spec) => (
            <form.Field key={spec.name} name={spec.name}>
              {(field) => (
                <SettingField field={field} list={spec.name === "market" ? marketList : undefined}
                  spec={spec.name === "leverage" ? { ...spec, hint: leverageHint(markets, marketsError !== null, market) } : spec} />
              )}
            </form.Field>
          ))}
        </FieldSet>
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
