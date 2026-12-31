import { createFileRoute } from "@tanstack/react-router"
import { AssistantSettingsScreen } from "@/features/assistant/settings-screen"

export const Route = createFileRoute("/_protected/assistant/settings")({ component: AssistantSettingsPage })

function AssistantSettingsPage() {
  const { scope } = Route.useRouteContext()
  return <AssistantSettingsScreen scope={scope} />
}
