import { createFileRoute, notFound } from "@tanstack/react-router"
import { zResourceId } from "@/api/generated/zod.gen"
import { EditEntryScreen } from "@/features/journal/journal-edit-screens"

export const Route = createFileRoute("/_protected/journal/$entryId/edit")({
  beforeLoad: ({ params }) => { if (!zResourceId.safeParse(params.entryId).success) throw notFound() },
  component: EditEntryPage,
})

function EditEntryPage() {
  const { scope } = Route.useRouteContext()
  const { entryId } = Route.useParams()
  return <EditEntryScreen scope={scope} entryId={entryId} />
}
