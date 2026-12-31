import { createFileRoute } from "@tanstack/react-router"
import { NewEntryScreen } from "@/features/journal/journal-edit-screens"

export const Route = createFileRoute("/_protected/journal/new")({ component: NewEntryPage })

function NewEntryPage() {
  const { scope } = Route.useRouteContext()
  return <NewEntryScreen scope={scope} />
}
