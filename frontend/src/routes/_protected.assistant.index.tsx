import { createFileRoute } from "@tanstack/react-router"
import { AssistantScreen } from "@/features/assistant/assistant-screen"

export const Route = createFileRoute("/_protected/assistant/")({ component: AssistantPage })

function AssistantPage() {
  const { scope } = Route.useRouteContext()
  return <AssistantScreen scope={scope} />
}
