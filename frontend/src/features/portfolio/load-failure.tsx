import { Link } from "@tanstack/react-router"
import { HTTPError } from "@/api/http"
import { LoadFailure } from "@/components/load-status"
import { Button } from "@/components/ui/button"

const messages: Record<string, string> = {
  controller_not_configured: "Il pannello non è collegato a un controller, quindi non ci sono risultati da mostrare.",
  controller_unavailable: "Il controller dei bot non risponde, quindi i valori attuali non sono noti.",
  analysis_too_large: "Il periodo contiene troppe operazioni. Scegli un periodo più breve o un solo bot.",
}

export function PortfolioLoadFailure({ error, retry }: { error: unknown; retry: () => void }) {
  const message = error instanceof HTTPError && error.code ? messages[error.code] : undefined
  if (message) {
    return (
      <div className="space-y-4">
        <p role="alert">{message}</p>
        <Button type="button" variant="outline" className="h-10 px-4" onClick={retry}>Riprova</Button>
      </div>
    )
  }
  return (
    <LoadFailure error={error} retry={retry}
      forbidden="Il tuo account non può avere bot. Accedi con un account creato da un amministratore."
      missing={(
        <>
          <p role="alert">Questo bot non esiste o appartiene a un altro utente.</p>
          <Link to="/analysis" className="underline underline-offset-4">Analizza tutti i tuoi bot</Link>
        </>
      )} />
  )
}
