import { createFileRoute, notFound } from "@tanstack/react-router"
import { z } from "zod"
import { zResourceId } from "@/api/generated/zod.gen"
import { BotDetailScreen } from "@/features/bots/bot-detail-screen"

export const Route = createFileRoute("/_protected/bots/$botId/")({
  beforeLoad: ({ params }) => { if (!zResourceId.safeParse(params.botId).success) throw notFound() },
  validateSearch: (search: Record<string, unknown>): { before?: number } => {
    const before = z.int().min(1).max(2 ** 31 - 1).safeParse(search.before)
    return before.success ? { before: before.data } : {}
  },
  component: BotPage,
})

function BotPage() {
  const { scope } = Route.useRouteContext()
  const { botId } = Route.useParams()
  const { before } = Route.useSearch()
  return <BotDetailScreen scope={scope} botId={botId} before={before} />
}
