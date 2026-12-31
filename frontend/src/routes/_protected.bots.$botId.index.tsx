import { createFileRoute, notFound } from "@tanstack/react-router"
import { zResourceId } from "@/api/generated/zod.gen"
import { BotDetailScreen } from "@/features/bots/bot-detail-screen"

export const Route = createFileRoute("/_protected/bots/$botId/")({
  beforeLoad: ({ params }) => { if (!zResourceId.safeParse(params.botId).success) throw notFound() },
  component: BotPage,
})

function BotPage() {
  const { scope } = Route.useRouteContext()
  const { botId } = Route.useParams()
  return <BotDetailScreen scope={scope} botId={botId} />
}
