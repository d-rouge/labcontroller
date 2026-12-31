import { expect, it } from "vitest"
import { compareSearch } from "./search"

it("keeps up to four different and valid backtests", () => {
  const ids = ["1", "2", "3", "4", "5"].map((digit) => digit.repeat(32))
  expect(compareSearch({ ids: [ids[0], ids[0], "../x", 7, ...ids] })).toEqual({ ids: ids.slice(0, 4) })
  expect(compareSearch({ ids: "x" })).toEqual({})
})
