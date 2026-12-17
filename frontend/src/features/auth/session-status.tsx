import { Link } from "@tanstack/react-router"
import { Button } from "@/components/ui/button"
import { HTTPError, InvalidResponseError, NetworkError } from "@/api/http"

export function SessionLoading({ message = "Verifica della sessione…" }: { message?: string }) {
  return <main className="grid min-h-dvh place-items-center px-6"><p role="status">{message}</p></main>
}

export function SessionError({ error, retry }: { error: unknown; retry: () => void }) {
  let message = "Il servizio di sessione non è disponibile."
  if (error instanceof HTTPError && error.status === 403) {
    message = "L’account non è autorizzato ad accedere alla dashboard."
  } else if (error instanceof NetworkError) {
    message = "Impossibile raggiungere il server. Controlla la connessione."
  } else if (error instanceof InvalidResponseError) {
    message = "Il server ha restituito una risposta di sessione non valida."
  }

  return (
    <main className="grid min-h-dvh place-items-center px-6">
      <section className="w-full max-w-md space-y-5">
        <h1 className="text-3xl font-semibold tracking-tight">Accesso alla dashboard</h1>
        <p role="alert" className="text-muted-foreground">{message}</p>
        <div className="flex flex-wrap items-center gap-5">
          <Button type="button" onClick={retry} className="h-10 px-4">Riprova</Button>
          <Link to="/login" className="text-sm underline underline-offset-4">Torna all’accesso</Link>
        </div>
      </section>
    </main>
  )
}
