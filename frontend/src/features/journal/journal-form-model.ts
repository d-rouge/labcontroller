import { z } from "zod"
import type { JournalContent, JournalEntry } from "@/api/generated/types.gen"
import { zJournalTag, zJournalTitle } from "@/api/generated/zod.gen"
import type { NewEntrySearch } from "./search"

export const textLimit = 10_000
const tagLimit = 10

// Fields hold what the user typed. Tags are separated by commas. An empty botId or tradeId means none.
export type JournalFormValues = { day: string; title: string; text: string; tags: string; botId: string; tradeId: string }

export function newEntryValues(about: NewEntrySearch = {}, now = new Date()): JournalFormValues {
  const day = [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((part) => String(part).padStart(2, "0")).join("-")
  return { day, title: "", text: "", tags: "", botId: about.botId ?? "", tradeId: about.tradeId ?? "" }
}

export function entryValues({ day, title, text, tags, bot, tradeId }: JournalEntry): JournalFormValues {
  return { day, title, text, tags: tags.join(", "), botId: bot?.id ?? "", tradeId: tradeId ?? "" }
}

const oneLine = (value: string) => value.replace(/\s+/g, " ").trim()

// Text pasted from other programs can carry invisible control characters, which the server refuses.
const printable = (value: string) => Array.from(value)
  .filter((character) => character === "\n" || character === "\t" || (character >= " " && character !== "\u007F")).join("")

// The limits match the API contract, which checks them again.
export const journalFormSchema = z.object({
  day: z.iso.date({ error: "Inserisci una data valida.", abort: true }).refine((day) => day >= "2000-01-01" && day <= "2099-12-31", "Inserisci una data tra il 2000 e il 2099."),
  title: z.string().transform((value) => printable(oneLine(value)))
    .refine((value) => zJournalTitle.safeParse(value).success, "Inserisci un titolo di al massimo 120 caratteri."),
  text: z.string().transform(printable).superRefine((value, context) => {
    if (value.length > textLimit) {
      context.addIssue({ code: "custom", message: `Il testo ha ${value.length} caratteri: il massimo è ${textLimit}.` })
    }
  }),
  tags: z.string()
    .transform((value) => [...new Set(value.split(",").map((tag) => printable(oneLine(tag)).toLowerCase()).filter(Boolean))])
    .refine((tags) => tags.length <= tagLimit, `Inserisci al massimo ${tagLimit} etichette.`)
    .refine((tags) => tags.every((tag) => zJournalTag.safeParse(tag).success), "Ogni etichetta può avere al massimo 32 caratteri."),
  botId: z.string(),
  tradeId: z.string(),
})

export function journalContent(values: JournalFormValues): JournalContent {
  const { botId, tradeId, ...content } = journalFormSchema.parse(values)
  return { ...content, ...(botId && { botId }), ...(botId && tradeId && { tradeId }) }
}
