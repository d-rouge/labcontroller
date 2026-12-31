import { z } from "zod"
import { zResourceId } from "@/api/generated/zod.gen"

export const compareLimit = 4

export type CompareSearch = { ids?: string[] }

/** Keeps up to four different backtests. */
export function compareSearch(input: Record<string, unknown>): CompareSearch {
  const ids = z.array(z.unknown()).safeParse(input.ids)
  if (!ids.success) return {}
  const valid = ids.data.flatMap((id) => { const parsed = zResourceId.safeParse(id); return parsed.success ? [parsed.data] : [] })
  return { ids: [...new Set(valid)].slice(0, compareLimit) }
}

/** What the form of a new backtest starts from. */
export type SourceSearch = { botId?: string; backtestId?: string }

export function sourceSearch(input: Record<string, unknown>): SourceSearch {
  const botId = zResourceId.safeParse(input.botId), backtestId = zResourceId.safeParse(input.backtestId)
  if (backtestId.success) return { backtestId: backtestId.data }
  return botId.success ? { botId: botId.data } : {}
}
