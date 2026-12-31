import { expect, it } from "vitest"
import { journalContent, journalFormSchema, newEntryValues, textLimit } from "./journal-form-model"

const values = { day: "2026-12-30", title: "Ingresso", text: "", tags: "", botId: "", tradeId: "" }
const errors = (change: Partial<typeof values>) =>
  journalFormSchema.safeParse({ ...values, ...change }).error?.issues.map(({ path }) => path[0]) ?? []

it("cleans what the user typed before sending it", () => {
  expect(journalContent({
    ...values, title: "  Ingresso \t anticipato ", text: "Riga uno\n\tRiga\u000B due\u0000", tags: " Disciplina, BTC ,, btc,primo  trade ",
  })).toEqual({
    day: "2026-12-30", title: "Ingresso anticipato", text: "Riga uno\n\tRiga due", tags: ["disciplina", "btc", "primo trade"],
  })
  const botId = "a".repeat(32)
  expect(journalContent({ ...values, botId, tradeId: "BTC:1:LONG" })).toMatchObject({ botId, tradeId: "BTC:1:LONG" })
  expect(journalContent({ ...values, tradeId: "BTC:1:LONG" })).not.toHaveProperty("tradeId")
})

it("reports the field that the server would refuse", () => {
  expect(errors({})).toEqual([])
  expect(errors({ day: "" })).toEqual(["day"])
  expect(errors({ day: "0026-12-30" })).toEqual(["day"])
  expect(errors({ title: "   " })).toEqual(["title"])
  expect(errors({ title: "a".repeat(121) })).toEqual(["title"])
  expect(errors({ text: "a".repeat(textLimit) })).toEqual([])
  expect(errors({ text: "a".repeat(textLimit + 1) })).toEqual(["text"])
  expect(errors({ tags: Array.from({ length: 11 }, (_, index) => `t${index}`).join() })).toEqual(["tags"])
  expect(errors({ tags: "a".repeat(33) })).toEqual(["tags"])
})

it("starts a new note on the user's local day", () => {
  expect(newEntryValues({}, new Date(2026, 0, 5, 0, 30)).day).toBe("2026-01-05")
  expect(newEntryValues({}, new Date(2026, 0, 5, 23, 30)).day).toBe("2026-01-05")
})
