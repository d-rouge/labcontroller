import { createFileRoute } from "@tanstack/react-router"
import { zResourceId } from "@/api/generated/zod.gen"
import { BotListScreen } from "@/features/bots/bot-list-screen"

export const Route = createFileRoute("/_protected/bots/")({
  validateSearch: (search: Record<string, unknown>): { after?: string } => {
    const after = zResourceId.safeParse(search.after)
    return after.success ? { after: after.data } : {}
  },
  component: BotsPage,
})

function BotsPage() {
  const { scope } = Route.useRouteContext()
  const { after } = Route.useSearch()
  return <BotListScreen scope={scope} after={after} />
}
