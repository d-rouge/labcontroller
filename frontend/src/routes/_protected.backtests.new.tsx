import { createFileRoute } from "@tanstack/react-router"
import { NewBacktestScreen } from "@/features/backtests/new-backtest-screen"
import { sourceSearch } from "@/features/backtests/search"

export const Route = createFileRoute("/_protected/backtests/new")({
  validateSearch: sourceSearch,
  component: NewBacktestPage,
})

function NewBacktestPage() {
  const { scope } = Route.useRouteContext()
  return <NewBacktestScreen scope={scope} source={Route.useSearch()} />
}
