import { Link } from "@tanstack/react-router"
import { HTTPError, NetworkError } from "@/api/http"
import { Button } from "@/components/ui/button"

export function Loading() {
  return <p role="status" className="text-muted-foreground">Caricamento…</p>
}

export function LoadFailure({ error, retry }: { error: unknown; retry: () => void }) {
  if (error instanceof HTTPError && error.status === 404) {
    return (
      <div className="space-y-4">
        <p role="alert">Questo bot non esiste o appartiene a un altro utente.</p>
        <Link to="/bots" className="underline underline-offset-4">Vai ai tuoi bot</Link>
      </div>
    )
  }
  let message = "Non è stato possibile caricare i dati. Riprova tra poco."
  if (error instanceof HTTPError && error.status === 403) {
    message = "Il tuo account non può gestire bot. Accedi con un account creato da un amministratore."
  } else if (error instanceof NetworkError) {
    message = "Impossibile raggiungere il server. Controlla la connessione."
  }
  return (
    <div className="space-y-4">
      <p role="alert">{message}</p>
      <Button type="button" variant="outline" className="h-10 px-4" onClick={retry}>Riprova</Button>
    </div>
  )
}
