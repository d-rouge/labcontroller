import { queryOptions } from "@tanstack/react-query"
import type { Backtest, BacktestSettings } from "@/api/generated/types.gen"
import {
  cancelBacktest as cancelOperation, createBacktest as createOperation, getBacktest, getBacktestReport, listBacktests, listBacktestTrades,
} from "@/api/generated/sdk.gen"
import { zBacktest, zBacktestPage, zBacktestReport, zBotTradePage } from "@/api/generated/zod.gen"
import { request } from "@/api/http"

const key = (scope: string) => ["backtests", scope]
export const backtestListKey = (scope: string) => [...key(scope), "list"]

export const isActive = ({ state }: Backtest) => state === "queued" || state === "preparing" || state === "running"

// TanStack Query pauses the refetch while the page is hidden.

export const backtestListQuery = (scope: string, before?: string) => queryOptions({
  queryKey: [...backtestListKey(scope), before ?? null],
  queryFn: ({ signal }) => request(listBacktests({ query: { before, limit: 20 }, signal }), zBacktestPage, signal),
  refetchInterval: ({ state }) => state.data?.items.some(isActive) ? 5_000 : false,
  meta: { sessionScope: scope },
  retry: false,
})

export const backtestQuery = (scope: string, backtestId: string) => queryOptions({
  queryKey: [...key(scope), "detail", backtestId],
  queryFn: ({ signal }) => request(getBacktest({ path: { backtestId }, signal }), zBacktest, signal),
  refetchInterval: ({ state }) => state.data && isActive(state.data) ? 2_000 : false,
  meta: { sessionScope: scope },
  retry: false,
})

// The results of a completed backtest never change.

export const backtestReportQuery = (scope: string, backtestId: string) => queryOptions({
  queryKey: [...key(scope), "report", backtestId],
  queryFn: ({ signal }) => request(getBacktestReport({ path: { backtestId }, signal }), zBacktestReport, signal),
  staleTime: "static",
  meta: { sessionScope: scope },
  retry: false,
})

export const backtestTradesQuery = (scope: string, backtestId: string, before?: number) => queryOptions({
  queryKey: [...key(scope), "trades", backtestId, before ?? null],
  queryFn: ({ signal }) => request(listBacktestTrades({ path: { backtestId }, query: { before, limit: 20 }, signal }), zBotTradePage, signal),
  staleTime: "static",
  meta: { sessionScope: scope },
  retry: false,
})

/** Not safe to repeat automatically: each call adds a backtest. */
export const createBacktest = (settings: BacktestSettings, signal: AbortSignal) =>
  request(createOperation({ body: settings, signal }), zBacktest, signal)

export const cancelBacktest = (backtestId: string, signal: AbortSignal) =>
  request(cancelOperation({ path: { backtestId }, signal }), zBacktest, signal)
