import { createFileRoute, notFound } from "@tanstack/react-router"
import { zResourceId } from "@/api/generated/zod.gen"
import { EditBotScreen } from "@/features/bots/bot-edit-screens"

export const Route = createFileRoute("/_protected/bots/$botId/edit")({
  beforeLoad: ({ params }) => { if (!zResourceId.safeParse(params.botId).success) throw notFound() },
  component: EditBotPage,
})

function EditBotPage() {
  const { scope } = Route.useRouteContext()
  const { botId } = Route.useParams()
  return <EditBotScreen scope={scope} botId={botId} />
}
