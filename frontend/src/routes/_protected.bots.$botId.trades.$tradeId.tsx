import { createFileRoute, notFound } from "@tanstack/react-router"
import { zResourceId, zTradeId } from "@/api/generated/zod.gen"
import { TradeScreen } from "@/features/bots/trade-screen"

export const Route = createFileRoute("/_protected/bots/$botId/trades/$tradeId")({
  beforeLoad: ({ params }) => {
    if (!zResourceId.safeParse(params.botId).success || !zTradeId.safeParse(params.tradeId).success) throw notFound()
  },
  component: TradePage,
})

function TradePage() {
  const { scope } = Route.useRouteContext()
  const { botId, tradeId } = Route.useParams()
  return <TradeScreen scope={scope} botId={botId} tradeId={tradeId} />
}
