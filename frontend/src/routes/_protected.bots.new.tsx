import { createFileRoute } from "@tanstack/react-router"
import { NewBotScreen } from "@/features/bots/bot-edit-screens"

export const Route = createFileRoute("/_protected/bots/new")({ component: NewBotPage })

function NewBotPage() {
  const { scope } = Route.useRouteContext()
  return <NewBotScreen scope={scope} />
}
