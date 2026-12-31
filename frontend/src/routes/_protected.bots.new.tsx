import { createFileRoute } from "@tanstack/react-router"
import { zResourceId } from "@/api/generated/zod.gen"
import { NewBotScreen } from "@/features/bots/bot-edit-screens"

export const Route = createFileRoute("/_protected/bots/new")({
  validateSearch: (search: Record<string, unknown>): { backtestId?: string } => {
    const backtestId = zResourceId.safeParse(search.backtestId)
    return backtestId.success ? { backtestId: backtestId.data } : {}
  },
  component: NewBotPage,
})

function NewBotPage() {
  const { scope } = Route.useRouteContext()
  return <NewBotScreen scope={scope} backtestId={Route.useSearch().backtestId} />
}
