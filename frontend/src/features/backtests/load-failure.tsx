import { Link } from "@tanstack/react-router"
import { HTTPError } from "@/api/http"
import { LoadFailure } from "@/components/load-status"
import { Button } from "@/components/ui/button"

const messages: Record<string, string> = {
  controller_not_configured: "Il pannello non è collegato a un controller, quindi non ci sono backtest da mostrare.",
  controller_unavailable: "Il controller non risponde, quindi i backtest non si possono leggere ora.",
}

export function BacktestLoadFailure({ error, retry }: { error: unknown; retry: () => void }) {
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
      forbidden="Il tuo account non può avere backtest. Accedi con un account creato da un amministratore."
      missing={(
        <>
          <p role="alert">Questo backtest non esiste o appartiene a un altro utente.</p>
          <Link to="/backtests" className="underline underline-offset-4">Vai ai tuoi backtest</Link>
        </>
      )} />
  )
}
