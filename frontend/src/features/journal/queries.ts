import { queryOptions } from "@tanstack/react-query"
import type { JournalContent } from "@/api/generated/types.gen"
import {
  createJournalEntry, deleteJournalEntry, getJournalEntry, listBots, listJournalEntries, updateJournalEntry,
} from "@/api/generated/sdk.gen"
import { zBotPage, zJournalEntry, zJournalPage } from "@/api/generated/zod.gen"
import { request, requestEmpty } from "@/api/http"
import type { JournalSearch } from "./search"

export const journalListKey = (scope: string) => ["journal", scope, "list"]

export const journalListQuery = (scope: string, search: JournalSearch) => queryOptions({
  queryKey: [...journalListKey(scope), search],
  queryFn: ({ signal }) => request(listJournalEntries({ query: { ...search, limit: 20 }, signal }), zJournalPage, signal),
  meta: { sessionScope: scope },
  retry: false,
})

export const journalEntryQuery = (scope: string, entryId: string) => queryOptions({
  queryKey: ["journal", scope, "detail", entryId],
  queryFn: ({ signal }) => request(getJournalEntry({ path: { entryId }, signal }), zJournalEntry, signal),
  meta: { sessionScope: scope },
  retry: false,
})

// The key starts like the bot list, so saving a bot refreshes these choices too.
export const botChoicesQuery = (scope: string) => queryOptions({
  queryKey: ["bots", scope, "list", "choices"],
  queryFn: ({ signal }) => request(listBots({ query: { limit: 100 }, signal }), zBotPage, signal),
  meta: { sessionScope: scope },
  retry: false,
})

// Without a saved note this creates one, which is not safe to repeat automatically.
export function saveEntry(content: JournalContent, saved: { id: string; revision: number } | undefined, signal: AbortSignal) {
  return request(saved
    ? updateJournalEntry({ path: { entryId: saved.id }, body: { revision: saved.revision, content }, signal })
    : createJournalEntry({ body: content, signal }), zJournalEntry, signal)
}

export function removeEntry(entryId: string, signal: AbortSignal) {
  return requestEmpty(deleteJournalEntry({ path: { entryId }, signal }), signal)
}
