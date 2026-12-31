import { createFileRoute } from "@tanstack/react-router"
import { NewEntryScreen } from "@/features/journal/journal-edit-screens"
import { newEntrySearch } from "@/features/journal/search"

export const Route = createFileRoute("/_protected/journal/new")({
  validateSearch: newEntrySearch,
  component: NewEntryPage,
})

function NewEntryPage() {
  const { scope } = Route.useRouteContext()
  return <NewEntryScreen scope={scope} about={Route.useSearch()} />
}
