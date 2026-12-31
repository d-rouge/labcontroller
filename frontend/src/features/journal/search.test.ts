import { expect, it } from "vitest"
import { journalSearch } from "./search"

it("keeps valid filters and drops empty or malformed ones", () => {
  const id = "a".repeat(32)
  expect(journalSearch({ text: " stop ", tag: "BTC", botId: id, from: "2026-12-01", to: "2026-12-31", after: id }))
    .toEqual({ text: "stop", tag: "btc", botId: id, from: "2026-12-01", to: "2026-12-31", after: id })
  expect(journalSearch({ text: " ", tag: "", botId: "", from: "", to: "" })).toEqual({})
  expect(journalSearch({ text: ["a"], tag: "a,b", botId: "x", from: "2026-02-30", to: "ieri", after: 3, other: 1 })).toEqual({})
  expect(journalSearch({ text: 2026, tag: 5 })).toEqual({ text: "2026", tag: "5" })
  expect(journalSearch({ botId: id, tradeId: "BTC:1:LONG" })).toEqual({ botId: id, tradeId: "BTC:1:LONG" })
  expect(journalSearch({ tradeId: "BTC:1:LONG" })).toEqual({})
})
