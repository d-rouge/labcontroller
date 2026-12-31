import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { useState } from "react"
import type { JournalEntry } from "@/api/generated/types.gen"
import { Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { JournalForm } from "./journal-form"
import { JournalLoadFailure } from "./load-failure"
import { journalEntryQuery } from "./queries"
import type { NewEntrySearch } from "./search"

const page = "mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14"
const back = "mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4"

function useShowEntry() {
  const navigate = useNavigate()
  return ({ id }: JournalEntry) => void navigate({ to: "/journal/$entryId", params: { entryId: id }, replace: true })
}

export function NewEntryScreen({ scope, about }: { scope: string; about: NewEntrySearch }) {
  const showEntry = useShowEntry()
  return (
    <main className={page}>
      <Link to="/journal" className={back}>Tutte le note</Link>
      <PageHeading title="Nuova nota" />
      <JournalForm scope={scope} about={about} onSaved={showEntry} />
    </main>
  )
}

export function EditEntryScreen({ scope, entryId }: { scope: string; entryId: string }) {
  const { data, error, refetch } = useQuery({ ...journalEntryQuery(scope, entryId), staleTime: "static" })
  return (
    <main className={page}>
      <Link to="/journal/$entryId" params={{ entryId }} className={back}>Torna alla nota</Link>
      {data ? <EditEntry key={data.id} scope={scope} loaded={data} failed={error !== null} reload={async () => (await refetch()).data} />
        : error ? <JournalLoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
    </main>
  )
}

// Keeps the version the user started from, so a refresh in the background neither changes the form nor hides a conflict.
function EditEntry({ scope, loaded, failed, reload }: {
  scope: string
  loaded: JournalEntry
  failed: boolean
  reload: () => Promise<JournalEntry | undefined>
}) {
  const [entry, setEntry] = useState(loaded)
  const showEntry = useShowEntry()
  async function restart() {
    const current = await reload()
    if (current) setEntry(current)
  }
  return (
    <>
      <PageHeading title="Modifica nota" />
      <JournalForm key={entry.revision} scope={scope} entry={entry} onSaved={showEntry} onReload={() => void restart()} />
      {failed && <p role="alert" className="mt-4 text-sm text-destructive">Non è stato possibile caricare la versione attuale. Riprova tra poco.</p>}
    </>
  )
}
