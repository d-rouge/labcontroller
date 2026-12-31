import { z } from "zod"
import { zJournalTag, zResourceId, zTradeId } from "@/api/generated/zod.gen"

// The router reads a typed value such as 2026 as a number, so words are converted back to text.
const words = z.union([z.string(), z.number().transform(String)]).pipe(z.string().trim())

const filters = {
  text: words.pipe(z.string().min(1).max(100)),
  tag: words.pipe(z.string().toLowerCase()).pipe(zJournalTag),
  botId: zResourceId,
  tradeId: words.pipe(zTradeId),
  from: z.iso.date(),
  to: z.iso.date(),
}

export type JournalFilters = { [Name in keyof typeof filters]?: string }
export type JournalSearch = JournalFilters & { after?: string }

/** Keeps the valid search parameters and drops the others, including empty form fields. */
export function journalSearch(input: Record<string, unknown>): JournalSearch {
  const search: JournalSearch = {}
  for (const name of ["text", "tag", "botId", "tradeId", "from", "to"] as const) {
    const value = filters[name].safeParse(input[name])
    if (value.success) search[name] = value.data
  }
  // A trade is unique only within its bot.
  if (!search.botId) delete search.tradeId
  const after = zResourceId.safeParse(input.after)
  if (after.success) search.after = after.data
  return search
}

export type NewEntrySearch = { botId?: string; tradeId?: string }

/** Reads the bot and trade that a new note starts from. */
export function newEntrySearch(input: Record<string, unknown>): NewEntrySearch {
  const { botId, tradeId } = journalSearch(input)
  return { ...(botId && { botId }), ...(tradeId && { tradeId }) }
}
