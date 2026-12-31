import { createFileRoute } from "@tanstack/react-router"
import { JournalListScreen } from "@/features/journal/journal-list-screen"
import { journalSearch } from "@/features/journal/search"

export const Route = createFileRoute("/_protected/journal/")({
  validateSearch: journalSearch,
  component: JournalPage,
})

function JournalPage() {
  const { scope } = Route.useRouteContext()
  return <JournalListScreen scope={scope} search={Route.useSearch()} />
}
