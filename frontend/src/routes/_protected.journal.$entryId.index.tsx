import { createFileRoute, notFound } from "@tanstack/react-router"
import { zResourceId } from "@/api/generated/zod.gen"
import { JournalEntryScreen } from "@/features/journal/journal-entry-screen"

export const Route = createFileRoute("/_protected/journal/$entryId/")({
  beforeLoad: ({ params }) => { if (!zResourceId.safeParse(params.entryId).success) throw notFound() },
  component: EntryPage,
})

function EntryPage() {
  const { scope } = Route.useRouteContext()
  const { entryId } = Route.useParams()
  return <JournalEntryScreen scope={scope} entryId={entryId} />
}
