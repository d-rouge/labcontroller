import { Link } from "@tanstack/react-router"
import * as status from "@/components/load-status"

export { Loading } from "@/components/load-status"

export function LoadFailure(props: { error: unknown; retry: () => void }) {
  return (
    <status.LoadFailure {...props}
      forbidden="Il tuo account non può gestire bot. Accedi con un account creato da un amministratore."
      missing={(
        <>
          <p role="alert">Questo bot non esiste o appartiene a un altro utente.</p>
          <Link to="/bots" className="underline underline-offset-4">Vai ai tuoi bot</Link>
        </>
      )} />
  )
}
