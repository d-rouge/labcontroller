import { ArrowRight, LockKeyhole } from "lucide-react"
import { useEffect, useRef, useState, type SubmitEvent } from "react"
import terrain from "@/assets/login-terrain.webp"
import { Brand } from "@/components/brand"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { HTTPError, NetworkError, startSession } from "@/api/http"

function loginError(error: unknown) {
  if (error instanceof HTTPError) {
    if (error.status === 401) return "Nome utente o password non validi."
    if (error.status === 400) return "Controlla il nome utente e la password inseriti."
    if (error.status === 429) return "Troppi tentativi di accesso. Riprova tra poco."
  }
  if (error instanceof NetworkError) return "Impossibile raggiungere il server. Controlla la connessione."
  return "Il servizio di accesso non è disponibile. Riprova tra poco."
}

export function LoginScreen({ expired, onAuthenticated }: { expired?: boolean; onAuthenticated: () => void }) {
  const request = useRef<AbortController>(null)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string>()
  const [showExpired, setShowExpired] = useState(expired)

  useEffect(() => () => request.current?.abort(), [])

  async function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    if (request.current) return
    const form = event.currentTarget
    const values = new FormData(form)
    const username = values.get("username")
    const password = values.get("password")
    if (typeof username !== "string" || typeof password !== "string") {
      setError("Controlla il nome utente e la password inseriti.")
      return
    }
    const controller = new AbortController()
    request.current = controller
    setPending(true)
    setShowExpired(false)
    setError(undefined)
    try {
      await startSession({ username, password }, controller.signal)
      form.reset()
      onAuthenticated()
    } catch (failure) {
      if (!controller.signal.aborted) setError(loginError(failure))
    } finally {
      if (!controller.signal.aborted) {
        request.current = null
        setPending(false)
      }
    }
  }

  return (
    <main className="min-h-dvh lg:grid lg:grid-cols-[minmax(0,0.94fr)_minmax(0,1.06fr)]">
      <div className="relative isolate flex min-h-24 flex-col overflow-hidden bg-panel px-6 py-6 text-panel-foreground sm:px-10 lg:p-12 xl:p-14">
        <img src={terrain} alt="" className="absolute inset-0 -z-20 size-full object-cover object-[center_57%]" />
        <div aria-hidden="true" className="absolute inset-0 -z-10 bg-gradient-to-b from-[#0a1a14]/95 via-[#0a1a14]/35 to-transparent" />
        <Brand inverse />
        <p className="mt-15 hidden max-w-xl text-[clamp(2.5rem,4.4vw,5rem)] leading-[0.98] font-medium tracking-[-0.07em] text-balance lg:block xl:mt-21">
          Pannello di controllo del trading
        </p>
      </div>
      <div className="flex min-h-[calc(100dvh-6rem)] items-center justify-center px-6 py-12 sm:px-12 lg:px-14">
        <section className="w-full max-w-[26rem]" aria-labelledby="login-title">
          <div className="mb-7 grid size-12 place-items-center rounded-xl border border-border bg-secondary text-primary">
            <LockKeyhole aria-hidden="true" className="size-[22px]" strokeWidth={1.7} />
          </div>
          <h1 id="login-title" className="text-[clamp(2.55rem,4.5vw,4.35rem)] leading-[0.96] font-semibold tracking-[-0.075em]">
            Accedi alla<br className="hidden min-[380px]:block" /> dashboard
          </h1>
          <p className="mt-5 text-[16px] leading-7 text-muted-foreground">
            Inserisci le tue credenziali di LabController.
          </p>
          {showExpired && (
            <p role="alert" className="mt-6 rounded-lg border border-border bg-card p-3 text-sm text-muted-foreground">
              La sessione è scaduta. Accedi di nuovo per continuare.
            </p>
          )}
          <form method="post" className="mt-7 space-y-4" onSubmit={(event) => void submit(event)} aria-busy={pending}>
            <div className="space-y-2">
              <label htmlFor="username" className="block text-sm font-medium">Nome utente</label>
              <Input id="username" name="username" type="text" autoComplete="username" autoCapitalize="none"
                spellCheck={false} minLength={3} maxLength={64} required readOnly={pending}
                className="h-12 border-muted-foreground/60 bg-card px-3 text-base" />
            </div>
            <div className="space-y-2">
              <label htmlFor="password" className="block text-sm font-medium">Password</label>
              <Input id="password" name="password" type="password" autoComplete="current-password"
                maxLength={128} required readOnly={pending} className="h-12 border-muted-foreground/60 bg-card px-3 text-base" />
            </div>
            {error && (
              <p role="alert" className="rounded-lg border border-destructive/25 bg-card p-3 text-sm text-destructive">
                {error}
              </p>
            )}
            <Button type="submit" disabled={pending} className="mt-1 h-[3.4rem] w-full justify-between px-4 text-[15px] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
              {pending ? "Accesso in corso…" : "Accedi"}
              <ArrowRight aria-hidden="true" className="size-5" />
            </Button>
          </form>
        </section>
      </div>
    </main>
  )
}
