import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Plus } from "lucide-react"
import { useEffect, useRef, useState, type ReactNode, type RefObject } from "react"
import type { ExchangeAccount, ExchangeKey } from "@/api/generated/types.gen"
import { FormField } from "@/components/form-field"
import { LoadFailure, Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { useSessionActivity } from "@/features/auth/use-session-activity"
import { accountFailure, checkAccount, checkKey, newAccountValues, newKeyValues, shortAddress } from "./model"
import { exchangeAccountsQuery, removeAccount, removeKey, saveAccount, saveKey } from "./queries"

const card = "rounded-xl bg-card p-5 ring-1 ring-foreground/10 md:p-6"
const external = "underline underline-offset-4"

export function ExchangeAccountsScreen({ scope }: { scope: string }) {
  const { data, error, refetch } = useQuery(exchangeAccountsQuery(scope))
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <PageHeading title="Conti" />
      <p className="mt-3 max-w-3xl text-muted-foreground">
        I conti di prova su Hyperliquid testnet e le chiavi con cui i tuoi bot inviano gli ordini. Una chiave può operare ma non prelevare. Viene cifrata e nessuno può rileggerla dal pannello, nemmeno un amministratore.
      </p>
      <div className="mt-8 space-y-6">
        {data ? data.enabled ? (
          <>
            {data.items.length === 0 && <p className={`${card} text-muted-foreground`}>Non hai ancora registrato nessun conto.</p>}
            {data.items.map((account) => <Account key={account.accountId} scope={scope} account={account} />)}
            <NewAccount scope={scope} />
          </>
        ) : (
          <p role="status" className={`${card} max-w-3xl`}>
            Il controller lavora solo in modalità paper. Per usare i conti di prova, chi gestisce il server deve impostare la chiave di cifratura e il database dei bot.
          </p>
        ) : error ? (
          <LoadFailure error={error} retry={() => void refetch()} missing={null}
            forbidden="Il tuo account non può gestire conti. Accedi con un account creato da un amministratore." />
        ) : <Loading />}
      </div>
    </main>
  )
}

// Every change reads the list again, also after a failure, because a request without an answer may have been applied.
function useAccountChange<Values>(scope: string, change: (values: Values, signal: AbortSignal) => Promise<unknown>, onSuccess?: () => void) {
  const client = useQueryClient()
  const request = useRef<AbortController>(null)
  useEffect(() => () => request.current?.abort(), [])
  return useMutation({
    mutationFn: (values: Values) => change(values, (request.current = new AbortController()).signal),
    meta: { sessionScope: scope },
    // A key must not stay in the mutation cache.
    gcTime: 0,
    onSuccess,
    onSettled: () => client.invalidateQueries({ queryKey: exchangeAccountsQuery(scope).queryKey }),
  })
}

function focusInvalid(form: RefObject<HTMLFormElement | null>) {
  requestAnimationFrame(() => form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus())
}

function Account({ scope, account }: { scope: string; account: ExchangeAccount }) {
  const { accountId, name, address, keys } = account
  const heading = useRef<HTMLHeadingElement>(null)
  const headingId = `account-${accountId}`
  const removal = useAccountChange<void>(scope, (_, signal) => removeAccount(accountId, signal))
  const used = keys.some((key) => key.usedByBot !== undefined)
  return (
    <section aria-labelledby={headingId} className={card}>
      <h2 id={headingId} ref={heading} tabIndex={-1} className="text-xl font-semibold wrap-anywhere outline-none">{name}</h2>
      <p className="mt-1 text-sm text-muted-foreground">Hyperliquid testnet · <span className="font-mono wrap-anywhere">{address}</span></p>
      {keys.length === 0 ? (
        <p className="mt-5 text-sm text-muted-foreground">Nessuna chiave. Ogni bot ne vuole una sua.</p>
      ) : (
        <ul aria-label={`Chiavi di ${name}`} className="mt-5 divide-y divide-border border-y border-border">
          {keys.map((key) => <Key key={key.keyId} scope={scope} accountId={accountId} value={key} onRemoved={() => heading.current?.focus()} />)}
        </ul>
      )}
      <div className="mt-5 flex flex-wrap items-start gap-3">
        <NewKey scope={scope} accountId={accountId} name={name} />
        {!used && (
          <Removal label="Elimina conto" name={name} question={`Eliminare il conto ${name} con le sue chiavi? Su Hyperliquid non cambia niente.`}
            change={removal} />
        )}
      </div>
    </section>
  )
}

function Key({ scope, accountId, value, onRemoved }: { scope: string; accountId: string; value: ExchangeKey; onRemoved: () => void }) {
  const { keyId, label, agentAddress, usedByBot } = value
  const change = useAccountChange<void>(scope, (_, signal) => removeKey(accountId, keyId, signal), onRemoved)
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 py-3">
      <div className="min-w-0">
        <p className="font-medium wrap-anywhere">{label}</p>
        <p className="text-sm text-muted-foreground">
          Wallet API <span className="font-mono" title={agentAddress}>{shortAddress(agentAddress)}</span>{" · "}
          {usedByBot ? <Link to="/bots/$botId" params={{ botId: usedByBot }} className={external}>In uso da un bot</Link> : "Libera"}
        </p>
      </div>
      {!usedByBot && (
        <Removal label="Elimina" name={label} change={change}
          question={`Eliminare la chiave ${label}? Il wallet API resta approvato su Hyperliquid finché non lo revochi lì.`} />
      )}
    </li>
  )
}

// The button that opened the question is gone, so the question takes the focus.
function focusOnMount(question: HTMLElement | null) {
  question?.focus()
}

function Removal({ label, name, question, change }: {
  label: string
  name: string
  question: string
  change: ReturnType<typeof useAccountChange<void>>
}) {
  const [confirming, setConfirming] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  if (!confirming) {
    return (
      <Button ref={button} type="button" variant="outline" className="h-10 px-4" aria-label={`${label}: ${name}`} onClick={() => setConfirming(true)}>
        {label}
      </Button>
    )
  }
  return (
    <div role="group" aria-label={`${label}: ${name}`} className="w-full space-y-3 rounded-lg border border-border p-4">
      <p ref={focusOnMount} tabIndex={-1} className="max-w-prose font-medium wrap-anywhere outline-none">{question}</p>
      <div className="flex flex-wrap gap-3">
        <Button type="button" variant="destructive" className="h-10 px-4" disabled={change.isPending} onClick={() => change.mutate()}>
          {change.isPending ? "Eliminazione…" : "Elimina definitivamente"}
        </Button>
        <Button type="button" variant="outline" className="h-10 px-4" disabled={change.isPending}
          onClick={() => { change.reset(); setConfirming(false); requestAnimationFrame(() => button.current?.focus()) }}>
          Annulla
        </Button>
      </div>
      {change.isError && <p role="alert" className="text-sm text-destructive">{accountFailure(change.error)}</p>}
    </div>
  )
}

function Steps({ children }: { children: ReactNode }) {
  return <ol className="max-w-prose list-decimal space-y-1 pl-5 text-sm text-muted-foreground">{children}</ol>
}

function NewKey({ scope, accountId, name }: { scope: string; accountId: string; name: string }) {
  const [open, setOpen] = useState(false)
  const [values, setValues] = useState(newKeyValues)
  const [errors, setErrors] = useState<ReturnType<typeof checkKey>>({})
  const form = useRef<HTMLFormElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const extendSession = useSessionActivity()
  const close = () => {
    setValues(newKeyValues)
    setErrors({})
    setOpen(false)
    requestAnimationFrame(() => button.current?.focus())
  }
  const save = useAccountChange<typeof newKeyValues>(scope, (key, signal) => saveKey(accountId, key, signal), close)

  function change(next: Partial<typeof values>) {
    setValues((previous) => ({ ...previous, ...next }))
    setErrors({})
  }
  function submit() {
    if (save.isPending) return
    const found = checkKey(values)
    setErrors(found)
    if (Object.keys(found).length > 0) focusInvalid(form)
    else save.mutate(values)
  }

  if (!open) {
    return (
      <Button ref={button} type="button" className="h-10 px-4" aria-label={`Aggiungi chiave a ${name}`} onClick={() => setOpen(true)}>
        <Plus aria-hidden="true" />
        Aggiungi chiave
      </Button>
    )
  }
  return (
    <form ref={form} noValidate aria-label={`Nuova chiave di ${name}`} aria-busy={save.isPending} className="w-full space-y-5 rounded-lg border border-border p-4"
      onInput={extendSession} onSubmit={(event) => { event.preventDefault(); submit() }}>
      <Steps>
        <li>Apri <a href="https://app.hyperliquid-testnet.xyz/API" target="_blank" rel="noreferrer" className={external}>la pagina API di Hyperliquid testnet</a> con questo conto.</li>
        <li>Scegli un nome, genera un wallet API nuovo e approvalo.</li>
        <li>Copia la sua chiave privata e incollala qui. Hyperliquid la mostra una volta sola.</li>
      </Steps>
      <fieldset disabled={save.isPending} className="grid min-w-0 items-start gap-5 sm:grid-cols-2">
        <legend className="sr-only">Dati della chiave</legend>
        <FormField label="Nome della chiave" hint="Per esempio il nome del bot che la userà." error={errors.label}>
          {(control) => (
            <Input {...control} name="label" autoFocus autoComplete="off" maxLength={64} required value={values.label}
              onChange={(event) => change({ label: event.target.value })} className="h-11 bg-card px-3" />
          )}
        </FormField>
        <FormField label="Chiave privata del wallet API" hint="Mai quella del conto. Non inserirla in nessun altro posto." error={errors.secret}>
          {(control) => (
            <Input {...control} name="secret" type="password" autoComplete="off" spellCheck={false} maxLength={80} required value={values.secret}
              onChange={(event) => change({ secret: event.target.value })} className="h-11 bg-card px-3" />
          )}
        </FormField>
      </fieldset>
      {save.isError && <p role="alert" className="text-sm text-destructive">{accountFailure(save.error)}</p>}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" disabled={save.isPending} className="h-11 px-5">{save.isPending ? "Controllo della chiave…" : "Salva chiave"}</Button>
        <Button type="button" variant="outline" disabled={save.isPending} className="h-11 px-4" onClick={() => { save.reset(); close() }}>Annulla</Button>
      </div>
    </form>
  )
}

function NewAccount({ scope }: { scope: string }) {
  const [values, setValues] = useState(newAccountValues)
  const [errors, setErrors] = useState<ReturnType<typeof checkAccount>>({})
  const form = useRef<HTMLFormElement>(null)
  const extendSession = useSessionActivity()
  const save = useAccountChange<typeof newAccountValues>(scope, saveAccount, () => setValues(newAccountValues))

  function change(next: Partial<typeof values>) {
    setValues((previous) => ({ ...previous, ...next }))
    setErrors({})
    save.reset()
  }
  function submit() {
    if (save.isPending) return
    const found = checkAccount(values)
    setErrors(found)
    if (Object.keys(found).length > 0) focusInvalid(form)
    else save.mutate(values)
  }

  return (
    <section aria-labelledby="new-account" className="border-t border-border pt-6">
      <h2 id="new-account" className="text-xl font-semibold">Registra un conto</h2>
      <p className="mt-1 max-w-prose text-sm text-muted-foreground">
        Serve solo l’indirizzo pubblico. Su testnet si usa denaro di prova. I conti con denaro reale non sono ancora disponibili.
      </p>
      <form ref={form} noValidate aria-busy={save.isPending} className="mt-5 space-y-5" onInput={extendSession}
        onSubmit={(event) => { event.preventDefault(); submit() }}>
        <fieldset disabled={save.isPending} className="grid min-w-0 items-start gap-5 md:grid-cols-[1fr_2fr]">
          <legend className="sr-only">Dati del conto</legend>
          <FormField label="Nome del conto" error={errors.name}>
            {(control) => (
              <Input {...control} name="name" autoComplete="off" maxLength={64} required value={values.name}
                onChange={(event) => change({ name: event.target.value })} className="h-11 bg-card px-3" />
            )}
          </FormField>
          <FormField label="Indirizzo pubblico" hint="L’indirizzo del conto su Hyperliquid testnet. Comincia con 0x." error={errors.address}>
            {(control) => (
              <Input {...control} name="address" autoComplete="off" spellCheck={false} maxLength={60} required value={values.address}
                onChange={(event) => change({ address: event.target.value })} className="h-11 bg-card px-3 font-mono" />
            )}
          </FormField>
        </fieldset>
        {save.isError && <p role="alert" className="text-sm text-destructive">{accountFailure(save.error)}</p>}
        <p role="status" className="text-sm empty:hidden">{save.isSuccess && "Conto registrato. Ora aggiungi una chiave per ogni bot."}</p>
        <Button type="submit" variant="outline" disabled={save.isPending} className="h-11 px-5">{save.isPending ? "Salvataggio…" : "Registra conto"}</Button>
      </form>
    </section>
  )
}
