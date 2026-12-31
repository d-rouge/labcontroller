import { queryOptions } from "@tanstack/react-query"
import type { BotSettings } from "@/api/generated/types.gen"
import { createBot, getBot, listBots, updateBot } from "@/api/generated/sdk.gen"
import { zBot, zBotPage } from "@/api/generated/zod.gen"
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
