import type { ReactNode } from "react"
import { HTTPError, NetworkError } from "@/api/http"
import { Button } from "@/components/ui/button"

export function Loading() {
  return <p role="status" className="text-muted-foreground">Caricamento…</p>
}

export function LoadFailure({ error, retry, forbidden, missing }: {
  error: unknown
  retry: () => void
  forbidden: string
  missing: ReactNode
}) {
  if (error instanceof HTTPError && error.status === 404) return <div className="space-y-4">{missing}</div>
  let message = "Non è stato possibile caricare i dati. Riprova tra poco."
  if (error instanceof HTTPError && error.status === 403) {
    message = forbidden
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
