import { queryOptions } from "@tanstack/react-query"
import { getAnalysis, getPortfolio } from "@/api/generated/sdk.gen"
import { zAnalysis, zPortfolio } from "@/api/generated/zod.gen"
import { request } from "@/api/http"
import type { AnalysisSearch } from "./search"

// TanStack Query pauses the refetch while the page is hidden.
export const portfolioQuery = (scope: string) => queryOptions({
  queryKey: ["portfolio", scope],
  queryFn: ({ signal }) => request(getPortfolio({ signal }), zPortfolio, signal),
  refetchInterval: 15_000,
  meta: { sessionScope: scope },
  retry: false,
})

export const analysisQuery = (scope: string, { mode = "paper", period = "30d", botId }: AnalysisSearch) => queryOptions({
  queryKey: ["analysis", scope, mode, period, botId ?? null],
  queryFn: ({ signal }) => request(getAnalysis({ query: { mode, period, botId }, signal }), zAnalysis, signal),
  // Changing a filter keeps the old charts until the new ones arrive, but never those of another session.
  placeholderData: (previous, query) => query?.queryKey[1] === scope ? previous : undefined,
  meta: { sessionScope: scope },
  retry: false,
})
