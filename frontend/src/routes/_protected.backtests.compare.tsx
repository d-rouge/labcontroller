import { createFileRoute } from "@tanstack/react-router"
import { CompareScreen } from "@/features/backtests/compare-screen"
import { compareSearch } from "@/features/backtests/search"

export const Route = createFileRoute("/_protected/backtests/compare")({
  validateSearch: compareSearch,
  component: ComparePage,
})

function ComparePage() {
  const { scope } = Route.useRouteContext()
  return <CompareScreen scope={scope} ids={Route.useSearch().ids ?? []} />
}
