import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { useEffect, useId, useRef, useState } from "react"
import type { AssistantSettings } from "@/api/generated/types.gen"
import { HTTPError, NetworkError } from "@/api/http"
import { FormField } from "@/components/form-field"
import { LoadFailure, Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { NativeSelect } from "@/components/ui/native-select"
import { useSessionActivity } from "@/features/auth/use-session-activity"
import { checkSettings, initialSettings, type SettingsErrors } from "./model"
import { assistantQuery, assistantSettingsQuery, removeSettings, saveSettings } from "./queries"
import { ServiceFacts } from "./service-facts"

const failures: Record<string, string> = {
  invalid_request: "Il server ha rifiutato i dati. Controlla che il modello appartenga al fornitore scelto.",
  assistant_key_required: "Per questo fornitore serve una chiave.",
  assistant_encryption_missing: "Il server non può ancora salvare chiavi. Chi lo gestisce deve impostare la chiave di cifratura.",
}

function failureMessage(error: unknown) {
  if (error instanceof NetworkError) return "Impossibile raggiungere il server. Controlla la connessione."
  return error instanceof HTTPError && error.code && failures[error.code] || "Operazione non riuscita. Riprova tra poco."
}

export function AssistantSettingsScreen({ scope }: { scope: string }) {
  const { data, error, refetch } = useQuery({ ...assistantSettingsQuery(scope), staleTime: "static" })
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <Link to="/assistant" className="mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4">Torna all’assistente</Link>
      <PageHeading title="Impostazioni dell’assistente" />
      {data ? data.encryptionReady ? <Settings scope={scope} settings={data} /> : (
        <p role="status" className="mt-8 max-w-3xl rounded-xl bg-card p-6 ring-1 ring-foreground/10">{failures.assistant_encryption_missing}</p>
      ) : (
        <div className="mt-8">
          {error ? (
            <LoadFailure error={error} retry={() => void refetch()} missing={null}
              forbidden="Il tuo account non può usare l’assistente. Accedi con un account creato da un amministratore." />
          ) : <Loading />}
        </div>
      )}
    </main>
  )
}

function Settings({ scope, settings }: { scope: string; settings: AssistantSettings }) {
  const { current, services } = settings
  const client = useQueryClient()
  const navigate = useNavigate()
  const extendSession = useSessionActivity()
  const element = useRef<HTMLFormElement>(null)
  const request = useRef<AbortController>(null)
  const modelsId = useId()
  const [values, setValues] = useState(() => initialSettings(settings))
  const [errors, setErrors] = useState<SettingsErrors>({})
  useEffect(() => () => request.current?.abort(), [])
  const option = services.find(({ service }) => service === values.service)
  const keepsKey = current?.keyReadable === true && current.service === values.service

  const signal = () => (request.current = new AbortController()).signal
  const leave = async () => {
    await client.invalidateQueries({ queryKey: assistantQuery(scope).queryKey })
    await navigate({ to: "/assistant" })
    client.removeQueries({ queryKey: assistantSettingsQuery(scope).queryKey })
  }
  // gcTime keeps the key from staying in the mutation cache.
  const save = useMutation({ mutationFn: () => saveSettings(values, signal()), meta: { sessionScope: scope }, gcTime: 0, onSuccess: leave })
  const remove = useMutation({ mutationFn: () => removeSettings(signal()), meta: { sessionScope: scope }, onSuccess: leave })
  const busy = save.isPending || remove.isPending
  const failure = save.error ?? remove.error

  function change(next: Partial<typeof values>) {
    setValues((previous) => ({ ...previous, ...next }))
    setErrors({})
  }

  function submit() {
    if (busy) return
    const found = checkSettings(values, keepsKey)
    setErrors(found)
    if (Object.keys(found).length > 0) {
      requestAnimationFrame(() => element.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus())
      return
    }
    remove.reset()
    save.mutate()
  }

  return (
    <>
      <p className="mt-3 max-w-3xl text-muted-foreground">
        Usi una tua chiave e paghi i tuoi consumi al fornitore. La chiave viene salvata cifrata: nessuno può rileggerla dal pannello, nemmeno un amministratore. Puoi sostituirla o eliminarla.
      </p>
      {current && !current.keyReadable && (
        <p role="alert" className="mt-6 max-w-3xl rounded-lg border border-destructive/25 bg-card p-4 text-sm text-destructive">
          La chiave salvata non è più utilizzabile, perché la cifratura del server è cambiata. Inseriscila di nuovo.
        </p>
      )}
      <form ref={element} noValidate aria-busy={busy} className="mt-8 max-w-3xl space-y-6" onInput={extendSession}
        onSubmit={(event) => { event.preventDefault(); submit() }}>
        <fieldset disabled={busy} className="min-w-0 space-y-6">
          <legend className="sr-only">Servizio AI</legend>
          <FormField label="Fornitore">
            {(control) => (
              <NativeSelect {...control} name="service" value={values.service} className="bg-card"
                onChange={(event) => {
                  const chosen = services.find(({ service }) => service === event.target.value)
                  if (chosen) change({ service: chosen.service, model: current?.service === chosen.service ? current.model : chosen.models[0] ?? "", apiKey: "" })
                }}>
                {services.map(({ service, name }) => <option key={service} value={service}>{name}</option>)}
              </NativeSelect>
            )}
          </FormField>
          <ServiceFacts service={values.service} name={option?.name ?? ""} />
          <FormField label="Chiave API" error={errors.apiKey}
            hint={keepsKey ? "Una chiave è già salvata. Lascia vuoto per tenerla." : "Imposta anche un tetto di spesa nel tuo account del fornitore."}>
            {(control) => (
              <Input {...control} name="apiKey" type="password" autoComplete="off" spellCheck={false} maxLength={500} required={!keepsKey}
                value={values.apiKey} onChange={(event) => change({ apiKey: event.target.value })} className="h-11 bg-card px-3" />
            )}
          </FormField>
          <div className="grid items-start gap-6 sm:grid-cols-2">
            <FormField label="Modello" error={errors.model} hint={`Per esempio ${option?.models.join(", ")}.`}>
              {(control) => (
                <>
                  <Input {...control} name="model" list={modelsId} autoComplete="off" spellCheck={false} maxLength={100} required value={values.model}
                    onChange={(event) => change({ model: event.target.value })} className="h-11 bg-card px-3" />
                  <datalist id={modelsId}>{option?.models.map((model) => <option key={model} value={model} />)}</datalist>
                </>
              )}
            </FormField>
            <FormField label="Domande al giorno" error={errors.dailyQuestions} hint="Un tuo limite, da 1 a 1000, contro spese inattese.">
              {(control) => (
                <Input {...control} name="dailyQuestions" inputMode="numeric" autoComplete="off" required value={values.dailyQuestions}
                  onChange={(event) => change({ dailyQuestions: event.target.value })} className="h-11 bg-card px-3" />
              )}
            </FormField>
          </div>
        </fieldset>
        {failure && <p role="alert" className="rounded-lg border border-destructive/25 bg-card p-4 text-sm text-destructive">{failureMessage(failure)}</p>}
        <div className="flex flex-wrap gap-3">
          <Button type="submit" disabled={busy} className="h-11 px-5">{save.isPending ? "Salvataggio…" : "Salva"}</Button>
          {current && (
            <Button type="button" variant="outline" disabled={busy} className="h-11 px-4" onClick={() => { save.reset(); remove.mutate() }}>
              {remove.isPending ? "Eliminazione…" : "Elimina chiave e spegni"}
            </Button>
          )}
        </div>
      </form>
    </>
  )
}
