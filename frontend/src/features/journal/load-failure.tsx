import { Link } from "@tanstack/react-router"
import { LoadFailure } from "@/components/load-status"

export function JournalLoadFailure(props: { error: unknown; retry: () => void }) {
  return (
    <LoadFailure {...props}
      forbidden="Il tuo account non può usare il journal. Accedi con un account creato da un amministratore."
      missing={(
        <>
          <p role="alert">Questa nota non esiste o appartiene a un altro utente.</p>
          <Link to="/journal" className="underline underline-offset-4">Vai al tuo journal</Link>
        </>
      )} />
  )
}
