import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { useId, useRef, useState } from "react"
import type { AssistantStatus } from "@/api/generated/types.gen"
import { HTTPError, NetworkError } from "@/api/http"
import { FormField } from "@/components/form-field"
import { LoadFailure, Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { Button, buttonVariants } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"
import { useSessionActivity } from "@/features/auth/use-session-activity"
import { cn } from "@/lib/utils"
import { Answer } from "./answer"
import { isPending } from "./model"
import { assistantQuery, useConversation, type Destination } from "./queries"

const maxQuestion = 2000

const examples = [
  "Come stanno andando i miei bot e quale pesa di più sul risultato?",
  "In quali situazioni perdo di più: mercato, direzione o motivo di uscita?",
  "Quale analisi mi conviene fare adesso con i dati che ho?",
]

const failures: Record<string, string> = {
  assistant_busy: "C’è già una tua domanda in corso, forse in un’altra scheda. Attendi la risposta e riprova.",
  assistant_daily_limit: "Hai usato tutte le domande di oggi. Il conteggio riparte a mezzanotte UTC.",
  rate_limited: "Troppe domande in corso nel pannello. Riprova tra poco.",
  assistant_refused: "Il servizio AI ha rifiutato di rispondere a questa domanda. Prova a formularla in un altro modo.",
  assistant_incomplete: "Il servizio AI non ha completato la risposta. Prova con una domanda più ristretta.",
  assistant_timeout: "La risposta ha richiesto troppo tempo. Prova con una domanda più ristretta.",
  assistant_unavailable: "Il servizio AI non è utilizzabile in questo momento. Se continua, controlla il credito e il modello nel tuo account del fornitore.",
  assistant_key_rejected: "Il fornitore ha rifiutato la tua chiave. Sostituiscila nelle impostazioni dell’assistente.",
  assistant_service_changed: "Hai cambiato fornitore o modello in un’altra scheda. Niente è stato inviato: controlla qui sotto dove vanno i dati e riprova.",
  assistant_not_configured: "L’assistente non ha più una chiave. Inseriscine una nelle impostazioni.",
}

function failureMessage(error: unknown) {
  if (error instanceof NetworkError) return "Il collegamento con il server si è interrotto prima della risposta. La domanda può essere stata contata."
  return error instanceof HTTPError && error.code && failures[error.code] || "Non è stato possibile ottenere una risposta. Riprova tra poco."
}

export function AssistantScreen({ scope }: { scope: string }) {
  const { data, error, refetch } = useQuery(assistantQuery(scope))
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <PageHeading title="Assistente">
        {data?.enabled && <Link to="/assistant/settings" className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4")}>Impostazioni</Link>}
      </PageHeading>
      {data ? data.service && data.model ? <Conversation scope={scope} status={data} to={{ service: data.service, model: data.model }} /> : (
        <div className="mt-8 max-w-3xl space-y-4 rounded-xl bg-card p-6 ring-1 ring-foreground/10">
          <p role="status" className="font-medium">L’assistente non è attivo.</p>
          <p className="text-muted-foreground">
            Per attivarlo, scegli un fornitore e inserisci la tua chiave API. Fino ad allora il pannello non invia i tuoi dati a nessun servizio AI.
          </p>
          <Link to="/assistant/settings" className={cn(buttonVariants(), "h-11 px-5")}>Configura l’assistente</Link>
        </div>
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

function Conversation({ scope, status, to }: { scope: string; status: AssistantStatus; to: Destination }) {
  const { exchanges, pending, ask, clear } = useConversation(scope)
  const extendSession = useSessionActivity()
  const field = useRef<HTMLTextAreaElement>(null)
  const journalId = useId()
  const [question, setQuestion] = useState("")
  const [journal, setJournal] = useState(false)
  const [error, setError] = useState<string>()
  const used = status.remainingQuestions === 0

  function submit() {
    if (pending || used) return
    const text = question.trim()
    if (!text) {
      setError("Scrivi una domanda.")
      field.current?.focus()
      return
    }
    ask(text, journal, to)
    setQuestion("")
    setError(undefined)
  }

  return (
    <>
      <p className="mt-3 max-w-3xl text-muted-foreground">
        Risponde usando solo i tuoi dati e indica dove li ha letti. Non può avviare o fermare bot, né cambiare impostazioni. Può sbagliare: controlla le fonti prima di decidere.
      </p>
      {exchanges.length === 0 ? (
        <section aria-label="Esempi di domande" className="mt-8">
          <h2 className="text-sm font-medium">Per iniziare</h2>
          <ul className="mt-3 flex flex-col items-start gap-2">
            {examples.map((example) => (
              <li key={example}>
                <Button type="button" variant="outline" className="h-auto min-h-10 bg-card px-4 py-2 text-left whitespace-normal"
                  onClick={() => { setQuestion(example); setError(undefined); field.current?.focus() }}>
                  {example}
                </Button>
              </li>
            ))}
          </ul>
        </section>
      ) : (
        <div role="log" aria-label="Conversazione" className="mt-8 space-y-6">
          {exchanges.map((exchange) => (
            <article key={exchange.id} className="rounded-xl bg-card p-5 ring-1 ring-foreground/10 md:p-6">
              <h2 className="mb-4 max-w-3xl font-semibold whitespace-pre-wrap wrap-anywhere">{exchange.question}</h2>
              {exchange.answer && <Answer answer={exchange.answer} />}
              {isPending(exchange) && <p className="text-muted-foreground">Leggo i tuoi dati e preparo la risposta. Può richiedere fino a due minuti.</p>}
              {exchange.error !== undefined && (
                <div className="space-y-3">
                  <p className="text-destructive">{failureMessage(exchange.error)}</p>
                  <Button type="button" variant="outline" className="h-10 px-4" disabled={pending}
                    onClick={() => { setQuestion(exchange.question); field.current?.focus() }}>
                    Riprendi la domanda
                  </Button>
                </div>
              )}
            </article>
          ))}
        </div>
      )}
      <form noValidate className="mt-8 max-w-3xl space-y-4" onInput={extendSession} onSubmit={(event) => { event.preventDefault(); submit() }}>
        <FormField label="Domanda" error={error}>
          {(control) => (
            <Textarea {...control} ref={field} name="question" value={question} maxLength={maxQuestion} required className="min-h-24 bg-card leading-relaxed"
              onChange={(event) => { setQuestion(event.target.value); setError(undefined) }}
              onKeyDown={(event) => {
                if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
                  event.preventDefault()
                  submit()
                }
              }} />
          )}
        </FormField>
        <div className="flex items-start gap-3">
          <input id={journalId} type="checkbox" checked={journal} onChange={(event) => setJournal(event.target.checked)}
            className="mt-0.5 size-5 shrink-0 accent-primary outline-none focus-visible:ring-3 focus-visible:ring-ring" />
          <label htmlFor={journalId} className="text-sm">Permetti di leggere anche le mie note del journal</label>
        </div>
        <p className="text-sm text-muted-foreground">
          La domanda, la conversazione e i dati letti per rispondere vengono inviati a {status.provider} (modello {status.model}). Il pannello non salva la conversazione.
        </p>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-3">
          <Button type="submit" disabled={pending || used} className="h-11 px-5">{pending ? "In attesa della risposta…" : "Chiedi"}</Button>
          {exchanges.length > 0 && (
            <Button type="button" variant="outline" className="h-11 px-4" disabled={pending} onClick={() => { clear(); field.current?.focus() }}>
              Nuova conversazione
            </Button>
          )}
          <p className="text-sm text-muted-foreground">
            {used ? "Hai usato tutte le domande di oggi. Il conteggio riparte a mezzanotte UTC."
              : status.remainingQuestions === 1 ? "Resta 1 domanda per oggi." : `Restano ${status.remainingQuestions} domande per oggi.`}
          </p>
        </div>
      </form>
    </>
  )
}
