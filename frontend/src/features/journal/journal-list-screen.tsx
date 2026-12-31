import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { Plus } from "lucide-react"
import type { SubmitEvent } from "react"
import { FormField } from "@/components/form-field"
import { Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { Button, buttonVariants } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { NativeSelect } from "@/components/ui/native-select"
import { cn } from "@/lib/utils"
import { formatDay } from "./format"
import { JournalLoadFailure } from "./load-failure"
import { botChoicesQuery, journalListQuery } from "./queries"
import { journalSearch, type JournalFilters, type JournalSearch } from "./search"
import { TagLinks } from "./tag-links"

export function JournalListScreen({ scope, search }: { scope: string; search: JournalSearch }) {
  const { after, ...filters } = search
  const { data, error, refetch } = useQuery(journalListQuery(scope, search))
  const filtered = Object.keys(filters).length > 0
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <PageHeading title="Journal">
        <Link to="/journal/new" className={cn(buttonVariants(), "h-11 px-4")}>
          <Plus aria-hidden="true" />
          Nuova nota
        </Link>
      </PageHeading>
      <Filters key={JSON.stringify(filters)} scope={scope} filters={filters} filtered={filtered} />
      <div className="mt-8">
        {data ? (
          <>
            {data.items.length === 0 ? (
              <p role="status" className="rounded-xl bg-card p-6 text-muted-foreground ring-1 ring-foreground/10">
                {after ? "Non ci sono altre note." : filtered ? "Nessuna nota corrisponde ai filtri."
                  : "Il journal è vuoto. Scrivi la prima nota: un’idea, un errore da non ripetere, il motivo di una scelta."}
              </p>
            ) : (
              <ul className="divide-y divide-border overflow-hidden rounded-xl bg-card ring-1 ring-foreground/10">
                {data.items.map(({ id, day, title, excerpt, tags, bot, tradeId }) => (
                  <li key={id} className="relative space-y-2 px-5 py-4 hover:bg-muted/50">
                    <p className="text-sm text-muted-foreground wrap-anywhere">
                      <time dateTime={day}>{formatDay(day)}</time>{bot && ` · ${bot.name}`}{tradeId && " · Operazione"}
                    </p>
                    <Link to="/journal/$entryId" params={{ entryId: id }}
                      className="block font-medium wrap-anywhere outline-none after:absolute after:inset-0 after:rounded-lg focus-visible:after:ring-3 focus-visible:after:ring-ring focus-visible:after:ring-inset">
                      {title}
                    </Link>
                    {excerpt && <p className="line-clamp-2 max-w-3xl text-sm wrap-anywhere text-muted-foreground">{excerpt}</p>}
                    <TagLinks tags={tags} />
                  </li>
                ))}
              </ul>
            )}
            {(after || data.next) && (
              <nav aria-label="Pagine del journal" className="mt-5 flex gap-6 text-sm">
                {after && <Link to="/journal" search={filters} className="underline underline-offset-4">Torna alle più recenti</Link>}
                {data.next && <Link to="/journal" search={{ ...filters, after: data.next }} className="underline underline-offset-4">Pagina successiva</Link>}
              </nav>
            )}
          </>
        ) : error ? <JournalLoadFailure error={error} retry={() => void refetch()} /> : <Loading />}
      </div>
    </main>
  )
}

function Filters({ scope, filters, filtered }: { scope: string; filters: JournalFilters; filtered: boolean }) {
  const navigate = useNavigate()
  const { data: bots } = useQuery(botChoicesQuery(scope))
  const control = "h-11 bg-card px-3"

  function apply(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = Object.fromEntries(new FormData(event.currentTarget))
    // The trade filter comes from a link and holds only for its bot.
    const tradeId = values.botId === filters.botId ? filters.tradeId : undefined
    void navigate({ to: "/journal", search: journalSearch({ ...values, tradeId }) })
  }

  return (
    <form role="search" aria-label="Filtra le note" onSubmit={apply}
      className="mt-8 grid grid-cols-2 items-end gap-4 lg:grid-cols-[2fr_1fr_1fr_1fr_1fr]">
      <div className="col-span-2 lg:col-span-1">
        <FormField label="Parole nel titolo o nel testo">
          {(attributes) => <Input {...attributes} name="text" type="search" maxLength={100} defaultValue={filters.text} className={control} />}
        </FormField>
      </div>
      <FormField label="Etichetta">
        {(attributes) => <Input {...attributes} name="tag" maxLength={32} autoCapitalize="none" defaultValue={filters.tag} className={control} />}
      </FormField>
      <FormField label="Bot">
        {(attributes) => (
          // The choices arrive after the first render, and an uncontrolled select applies its default only once.
          <NativeSelect {...attributes} key={bots ? "ready" : "loading"} name="botId" defaultValue={filters.botId ?? ""} className="bg-card">
            <option value="">Tutti</option>
            {bots?.items.map(({ id, settings }) => <option key={id} value={id}>{settings.name}</option>)}
            {filters.botId && !bots?.items.some(({ id }) => id === filters.botId) && <option value={filters.botId}>Bot selezionato</option>}
          </NativeSelect>
        )}
      </FormField>
      <FormField label="Dal">
        {(attributes) => <Input {...attributes} name="from" type="date" defaultValue={filters.from} className={control} />}
      </FormField>
      <FormField label="Al">
        {(attributes) => <Input {...attributes} name="to" type="date" defaultValue={filters.to} className={control} />}
      </FormField>
      <div className="col-span-full flex flex-wrap items-center gap-5">
        <Button type="submit" variant="outline" className="h-10 px-4">Filtra</Button>
        {filters.tradeId && <p className="text-sm">Solo le note su un’operazione</p>}
        {filtered && <Link to="/journal" className="text-sm underline underline-offset-4">Togli i filtri</Link>}
      </div>
    </form>
  )
}
