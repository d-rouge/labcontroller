import { createFileRoute } from "@tanstack/react-router"
import { AnalysisScreen } from "@/features/portfolio/analysis-screen"
import { analysisSearch } from "@/features/portfolio/search"

export const Route = createFileRoute("/_protected/analysis")({
  validateSearch: analysisSearch,
  component: AnalysisPage,
})

function AnalysisPage() {
  const { scope } = Route.useRouteContext()
  return <AnalysisScreen scope={scope} search={Route.useSearch()} />
}
