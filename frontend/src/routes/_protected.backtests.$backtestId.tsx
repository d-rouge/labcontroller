import { createFileRoute, notFound } from "@tanstack/react-router"
import { z } from "zod"
import { zResourceId } from "@/api/generated/zod.gen"
import { BacktestDetailScreen } from "@/features/backtests/backtest-detail-screen"

export const Route = createFileRoute("/_protected/backtests/$backtestId")({
  beforeLoad: ({ params }) => { if (!zResourceId.safeParse(params.backtestId).success) throw notFound() },
  validateSearch: (search: Record<string, unknown>): { before?: number } => {
    const before = z.int().min(1).max(2 ** 31 - 1).safeParse(search.before)
    return before.success ? { before: before.data } : {}
  },
  component: BacktestPage,
})

function BacktestPage() {
  const { scope } = Route.useRouteContext()
  const { backtestId } = Route.useParams()
  return <BacktestDetailScreen scope={scope} backtestId={backtestId} before={Route.useSearch().before} />
}
