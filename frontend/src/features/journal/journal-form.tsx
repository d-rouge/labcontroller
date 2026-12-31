import { revalidateLogic, useForm } from "@tanstack/react-form"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useBlocker } from "@tanstack/react-router"
import { useEffect, useRef, useState } from "react"
import type { JournalEntry } from "@/api/generated/types.gen"
import { HTTPError, NetworkError } from "@/api/http"
import { FormField } from "@/components/form-field"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { NativeSelect } from "@/components/ui/native-select"
import { Textarea } from "@/components/ui/textarea"
import { useSessionActivity } from "@/features/auth/use-session-activity"
import { entryValues, journalContent, journalFormSchema, newEntryValues, type JournalFormValues } from "./journal-form-model"
import { botChoicesQuery, journalEntryQuery, journalListKey, saveEntry } from "./queries"
import type { NewEntrySearch } from "./search"

function saveError(error: unknown, creating: boolean) {
  if (error instanceof HTTPError) {
    if (error.code === "invalid_bot") return "Il bot scelto non esiste più. Scegline un altro o nessuno."
    if (error.status === 400) return "Il server ha rifiutato la nota. Controlla i valori inseriti."
    if (error.status === 403) return "Il tuo account non può scrivere nel journal."
    if (error.status === 404) return "Questa nota non esiste più. Copia il testo se vuoi salvarlo in una nota nuova."
  }
  if (creating && !(error instanceof HTTPError && error.status < 500)) {
    return "Il server non ha confermato il salvataggio. Prima di riprovare controlla il journal in un’altra scheda: la nota potrebbe esserci già."
  }
  if (error instanceof NetworkError) return "Impossibile raggiungere il server. Controlla la connessione."
  return "Salvataggio non riuscito. Riprova tra poco."
}

export function JournalForm({ scope, entry, about, onSaved, onReload }: {
  scope: string
  entry?: JournalEntry
  about?: NewEntrySearch
  onSaved: (entry: JournalEntry) => void
  onReload?: () => void
}) {
  const client = useQueryClient()
  const element = useRef<HTMLFormElement>(null)
  const request = useRef<AbortController>(null)
  const saved = useRef(false)
  const extendSession = useSessionActivity()
  const [defaultValues] = useState(() => entry ? entryValues(entry) : newEntryValues(about))
  const bots = useQuery(botChoicesQuery(scope))
  useEffect(() => () => request.current?.abort(), [])

  const save = useMutation({
    mutationFn: (values: JournalFormValues) => {
      request.current = new AbortController()
      return saveEntry(journalContent(values), entry, request.current.signal)
    },
    meta: { sessionScope: scope },
    onSuccess: (result) => {
      saved.current = true
      client.setQueryData(journalEntryQuery(scope, result.id).queryKey, result)
      void client.invalidateQueries({ queryKey: journalListKey(scope) })
      onSaved(result)
    },
  })
  const form = useForm({
    defaultValues,
    validationLogic: revalidateLogic(),
    validators: { onDynamic: journalFormSchema },
    onSubmit: ({ value }) => save.mutate(value),
  })
  const unsaved = () => !saved.current && !form.state.isDefaultValue
  useBlocker({
    shouldBlockFn: () => unsaved() && !window.confirm("La nota ha modifiche non salvate. Vuoi uscire e perderle?"),
    enableBeforeUnload: unsaved,
  })
  const conflict = save.error instanceof HTTPError && save.error.status === 409

  async function submit() {
    if (save.isPending) return
    await form.handleSubmit()
    element.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus()
  }

  const choices = (bots.data?.items ?? []).map(({ id, settings }) => ({ id, name: settings.name }))
  if (entry?.bot && !choices.some(({ id }) => id === entry.bot?.id)) choices.unshift(entry.bot)
  if (about?.botId && !choices.some(({ id }) => id === about.botId)) choices.unshift({ id: about.botId, name: "Bot selezionato" })
  let botHint: string | undefined
  if (bots.isError) botHint = "Non è stato possibile caricare i tuoi bot."
  else if (bots.data?.next) botHint = "Sono elencati i primi 100 bot."
  else if (bots.data && choices.length === 0) botHint = "Non hai ancora bot da collegare."

  return (
    <form ref={element} noValidate aria-busy={save.isPending} className="mt-8 max-w-3xl space-y-6" onInput={extendSession}
      onSubmit={(event) => { event.preventDefault(); void submit() }}>
      <fieldset disabled={save.isPending} className="min-w-0 space-y-6">
        <legend className="sr-only">Nota</legend>
        <form.Field name="title">
          {(field) => (
            <FormField label="Titolo" error={field.state.meta.errors[0]?.message}>
              {(control) => (
                <Input {...control} name={field.name} value={field.state.value} onBlur={field.handleBlur} required autoComplete="off"
                  onChange={(event) => field.handleChange(event.target.value)} className="h-11 bg-card px-3" />
              )}
            </FormField>
          )}
        </form.Field>
        <div className="grid items-start gap-6 sm:grid-cols-2">
          <form.Field name="day">
            {(field) => (
              <FormField label="Giorno" error={field.state.meta.errors[0]?.message}>
                {(control) => (
                  <Input {...control} name={field.name} type="date" min="2000-01-01" max="2099-12-31" value={field.state.value}
                    onBlur={field.handleBlur} required onChange={(event) => field.handleChange(event.target.value)} className="h-11 bg-card px-3" />
                )}
              </FormField>
            )}
          </form.Field>
          <form.Field name="botId">
            {(field) => (
              <FormField label="Bot" hint={botHint}>
                {(control) => (
                  <NativeSelect {...control} name={field.name} value={field.state.value} onBlur={field.handleBlur}
                    onChange={(event) => {
                      field.handleChange(event.target.value)
                      // The trade belongs to the bot that was chosen before.
                      form.setFieldValue("tradeId", "")
                    }} className="bg-card">
                    <option value="">Nessuno</option>
                    {choices.map(({ id, name }) => <option key={id} value={id}>{name}</option>)}
                  </NativeSelect>
                )}
              </FormField>
            )}
          </form.Field>
        </div>
        <form.Field name="tradeId">
          {(field) => field.state.value && (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-secondary px-4 py-3 text-sm">
              <p>La nota è collegata a un’operazione di questo bot.</p>
              <Button type="button" variant="outline" className="h-9 px-3" onClick={() => field.handleChange("")}>Scollega operazione</Button>
            </div>
          )}
        </form.Field>
        <form.Field name="text">
          {(field) => (
            <FormField label="Testo" error={field.state.meta.errors[0]?.message}>
              {(control) => (
                <Textarea {...control} name={field.name} value={field.state.value} onBlur={field.handleBlur}
                  onChange={(event) => field.handleChange(event.target.value)} className="min-h-64 bg-card leading-relaxed" />
              )}
            </FormField>
          )}
        </form.Field>
        <form.Field name="tags">
          {(field) => (
            <FormField label="Etichette" hint="Separate da virgole, per esempio: disciplina, btc" error={field.state.meta.errors[0]?.message}>
              {(control) => (
                <Input {...control} name={field.name} value={field.state.value} onBlur={field.handleBlur} autoComplete="off"
                  onChange={(event) => field.handleChange(event.target.value)} className="h-11 bg-card px-3" />
              )}
            </FormField>
          )}
        </form.Field>
      </fieldset>
      {conflict ? (
        <div role="alert" className="space-y-3 rounded-lg border border-destructive/25 bg-card p-4 text-sm">
          <p>La nota è cambiata dopo che hai aperto questa pagina. Il salvataggio è stato fermato per non sovrascrivere la versione attuale.</p>
          <Button type="button" variant="outline" className="h-10 px-4" onClick={onReload}>Scarta le mie modifiche e ricarica</Button>
        </div>
      ) : save.isError && (
        <p role="alert" className="rounded-lg border border-destructive/25 bg-card p-4 text-sm text-destructive">
          {saveError(save.error, entry === undefined)}
        </p>
      )}
      <Button type="submit" disabled={save.isPending} className="h-11 px-5">
        {save.isPending ? "Salvataggio…" : entry ? "Salva modifiche" : "Salva nota"}
      </Button>
    </form>
  )
}
