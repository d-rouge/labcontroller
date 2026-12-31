import { queryOptions } from "@tanstack/react-query"
import type { BotMode, BotRun, BotSettings } from "@/api/generated/types.gen"
import {
  createBot, getBot, getBotAudit, getBotResults, getBotRun, getBotTrade, listBotRuns, listBots, listBotTrades, listMarkets,
  pauseBot, resumeBot, startBot, stopBot, updateBot,
} from "@/api/generated/sdk.gen"
import { zBot, zBotAudit, zBotPage, zBotResults, zBotRun, zBotRunList, zBotTrade, zBotTradePage, zMarketList } from "@/api/generated/zod.gen"
import { request } from "@/api/http"

const key = (scope: string) => ["bots", scope]

export const botListQuery = (scope: string, after?: string) => queryOptions({
  queryKey: [...key(scope), "list", after ?? null],
  queryFn: ({ signal }) => request(listBots({ query: { after }, signal }), zBotPage, signal),
  meta: { sessionScope: scope },
  retry: false,
})

export const botQuery = (scope: string, botId: string) => queryOptions({
  queryKey: [...key(scope), "detail", botId],
  queryFn: ({ signal }) => request(getBot({ path: { botId }, signal }), zBot, signal),
  meta: { sessionScope: scope },
  retry: false,
})

// Without a saved bot this creates one, which is not safe to repeat automatically.
export function saveBot(settings: BotSettings, saved: { id: string; revision: number } | undefined, signal: AbortSignal) {
  return request(saved
    ? updateBot({ path: { botId: saved.id }, body: { revision: saved.revision, settings }, signal })
    : createBot({ body: settings, signal }), zBot, signal)
}

export const marketsQuery = (scope: string, mode: BotMode = "paper") => queryOptions({
  queryKey: [...key(scope), "markets", mode],
  queryFn: ({ signal }) => request(listMarkets({ query: { mode }, signal }), zMarketList, signal),
  staleTime: 60_000,
  meta: { sessionScope: scope },
  retry: false,
})

// These follow a running bot. TanStack Query pauses the refetch while the page is hidden.

export const botRunsQuery = (scope: string) => queryOptions({
  queryKey: [...key(scope), "runs"],
  queryFn: ({ signal }) => request(listBotRuns({ signal }), zBotRunList, signal),
  refetchInterval: 10_000,
  meta: { sessionScope: scope },
  retry: false,
})

export const botRunQuery = (scope: string, botId: string) => queryOptions({
  queryKey: [...key(scope), "run", botId],
  queryFn: ({ signal }) => request(getBotRun({ path: { botId }, signal }), zBotRun, signal),
  refetchInterval: 5_000,
  meta: { sessionScope: scope },
  retry: false,
})

export const botResultsQuery = (scope: string, botId: string) => queryOptions({
  queryKey: [...key(scope), "results", botId],
  queryFn: ({ signal }) => request(getBotResults({ path: { botId }, signal }), zBotResults, signal),
  refetchInterval: 10_000,
  meta: { sessionScope: scope },
  retry: false,
})

export const botAuditQuery = (scope: string, botId: string) => queryOptions({
  queryKey: [...key(scope), "audit", botId],
  queryFn: ({ signal }) => request(getBotAudit({ path: { botId }, signal }), zBotAudit, signal),
  refetchInterval: 10 * 60_000,
  meta: { sessionScope: scope },
  retry: false,
})

export const botTradesQuery = (scope: string, botId: string, before?: number) => queryOptions({
  queryKey: [...key(scope), "trades", botId, before ?? null],
  queryFn: ({ signal }) => request(listBotTrades({ path: { botId }, query: { before, limit: 20 }, signal }), zBotTradePage, signal),
  refetchInterval: 15_000,
  meta: { sessionScope: scope },
  retry: false,
})

export const botTradeQuery = (scope: string, botId: string, tradeId: string) => queryOptions({
  queryKey: [...key(scope), "trade", botId, tradeId],
  queryFn: ({ signal }) => request(getBotTrade({ path: { botId, tradeId }, signal }), zBotTrade, signal),
  refetchInterval: ({ state }) => state.data?.closedAt ? false : 15_000,
  meta: { sessionScope: scope },
  retry: false,
})

export type BotCommand = "start" | "pause" | "resume" | "stop"

/** Sends a command. Starting uses the revision on screen, so a newer configuration is never started unseen. */
export function sendCommand(command: BotCommand, botId: string, revision: number, signal: AbortSignal): Promise<BotRun> {
  const target = { path: { botId }, signal }
  const send = { pause: pauseBot, resume: resumeBot, stop: stopBot }
  return request(command === "start" ? startBot({ ...target, body: { revision } }) : send[command](target), zBotRun, signal)
}
