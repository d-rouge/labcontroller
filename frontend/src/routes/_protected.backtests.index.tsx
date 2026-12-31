import { createFileRoute } from "@tanstack/react-router"
import { zResourceId } from "@/api/generated/zod.gen"
import { BacktestListScreen } from "@/features/backtests/backtest-list-screen"

export const Route = createFileRoute("/_protected/backtests/")({
  validateSearch: (search: Record<string, unknown>): { before?: string } => {
    const before = zResourceId.safeParse(search.before)
    return before.success ? { before: before.data } : {}
  },
  component: BacktestsPage,
})

function BacktestsPage() {
  const { scope } = Route.useRouteContext()
  return <BacktestListScreen scope={scope} before={Route.useSearch().before} />
}
