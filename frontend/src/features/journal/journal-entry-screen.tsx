import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { Pencil, Trash2 } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import type { JournalEntry } from "@/api/generated/types.gen"
import { Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { Button, buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { formatDay } from "./format"
import { JournalLoadFailure } from "./load-failure"
import { journalEntryQuery, journalListKey, removeEntry } from "./queries"
import { TagLinks } from "./tag-links"

export function JournalEntryScreen({ scope, entryId }: { scope: string; entryId: string }) {
  const { data, error, refetch } = useQuery(journalEntryQuery(scope, entryId))
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <Link to="/journal" className="mb-4 inline-block text-sm text-muted-foreground underline underline-offset-4">Tutte le note</Link>
      {data ? <Entry scope={scope} entry={data} /> : error ? <JournalLoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
    </main>
  )
}

function Entry({ scope, entry: { id, day, title, text, tags, bot, tradeId } }: { scope: string; entry: JournalEntry }) {
  return (
    <>
      <PageHeading title={title}>
        <Link to="/journal/$entryId/edit" params={{ entryId: id }} className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4")}>
          <Pencil aria-hidden="true" />
          Modifica
        </Link>
      </PageHeading>
      <p className="mt-3 mb-5 text-muted-foreground wrap-anywhere">
        <time dateTime={day}>{formatDay(day)}</time>
        {bot && <> · Bot <Link to="/bots/$botId" params={{ botId: bot.id }} className="text-foreground underline underline-offset-4">{bot.name}</Link></>}
        {bot && tradeId && <> · <Link to="/bots/$botId/trades/$tradeId" params={{ botId: bot.id, tradeId }} className="text-foreground underline underline-offset-4">Apri l’operazione</Link></>}
      </p>
      <TagLinks tags={tags} />
      {text
        ? <p className="mt-8 max-w-prose leading-relaxed wrap-anywhere whitespace-pre-wrap">{text}</p>
        : <p className="mt-8 text-muted-foreground">Questa nota non ha testo.</p>}
      <DeleteEntry scope={scope} entryId={id} />
    </>
  )
}

// The button that opened the question is gone, so the question takes the focus.
function focusOnMount(question: HTMLElement | null) {
  question?.focus()
}

function DeleteEntry({ scope, entryId }: { scope: string; entryId: string }) {
  const client = useQueryClient()
  const navigate = useNavigate()
  const request = useRef<AbortController>(null)
  const start = useRef<HTMLButtonElement>(null)
  const [confirming, setConfirming] = useState(false)
  useEffect(() => () => request.current?.abort(), [])
  const remove = useMutation({
    mutationFn: () => {
      request.current = new AbortController()
      return removeEntry(entryId, request.current.signal)
    },
    meta: { sessionScope: scope },
    onSuccess: async () => {
      void client.invalidateQueries({ queryKey: journalListKey(scope) })
      await navigate({ to: "/journal", replace: true })
      client.removeQueries({ queryKey: journalEntryQuery(scope, entryId).queryKey })
    },
  })

  function cancel() {
    setConfirming(false)
    remove.reset()
    // The button is back in the page only after this update.
    requestAnimationFrame(() => start.current?.focus())
  }

  return (
    <div className="mt-12 border-t border-border pt-6">
      {confirming ? (
        <div role="group" aria-labelledby="delete-question" className="space-y-4">
          <p id="delete-question" ref={focusOnMount} tabIndex={-1} className="font-medium outline-none">
            Eliminare questa nota? Non potrai recuperarla.
          </p>
          <div className="flex flex-wrap gap-3">
            <Button type="button" variant="destructive" className="h-10 px-4" disabled={remove.isPending} onClick={() => remove.mutate()}>
              {remove.isPending ? "Eliminazione…" : "Elimina definitivamente"}
            </Button>
            <Button type="button" variant="outline" className="h-10 px-4" disabled={remove.isPending} onClick={cancel}>Annulla</Button>
          </div>
          {remove.isError && <p role="alert" className="text-sm text-destructive">Eliminazione non confermata. Ricarica la pagina per controllare se la nota esiste ancora.</p>}
        </div>
      ) : (
        <Button ref={start} type="button" variant="outline" className="h-10 px-4" onClick={() => setConfirming(true)}>
          <Trash2 aria-hidden="true" />
          Elimina nota
        </Button>
      )}
    </div>
  )
}
