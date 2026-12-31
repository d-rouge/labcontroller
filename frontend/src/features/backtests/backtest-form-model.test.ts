import { describe, expect, it } from "vitest"
import { zBacktestSettings } from "@/api/generated/zod.gen"
import { botSettings, newBotValues } from "@/features/bots/bot-form-model"
import { backtestFormSchema, backtestSettings, botValues, fromBacktest, fromBot, lastDay, newBacktestValues, type BacktestFormValues } from "./backtest-form-model"

const values: BacktestFormValues = { ...newBacktestValues(), name: "Prova", market: "btc" }

function errors(changes: Partial<BacktestFormValues>) {
  const result = backtestFormSchema.safeParse({ ...values, ...changes })
  return result.success ? [] : result.error.issues.map((issue) => issue.path.join("."))
}

describe("backtest form", () => {
  it("turns both strategies into settings the API accepts, and back", () => {
    for (const strategy of ["emaAtrPullback", "regimeRouter"]) {
      const settings = backtestSettings({ ...values, strategy, stopScale: "1,5", capitalUsd: "1000,5" })
      expect(zBacktestSettings.safeParse(settings).success).toBe(true)
      expect(backtestSettings(fromBacktest(settings))).toEqual(settings)
    }
  })

  it("ignores the hidden fields of the other strategy", () => {
    expect(errors({ fastPeriod: "x" })).toEqual(["fastPeriod"])
    expect(errors({ fastPeriod: "x", strategy: "regimeRouter" })).toEqual([])
    expect(errors({ stopScale: "x" })).toEqual([])
    expect(errors({ stopScale: "x", strategy: "regimeRouter" })).toEqual(["stopScale"])
  })

  it.each<[Partial<BacktestFormValues>, string[]]>([
    [{ from: "" }, ["from"]],
    [{ from: "2026-02-10", to: "2026-02-09" }, ["to"]],
    [{ from: "2025-01-01", to: "2026-01-01" }, []],
    [{ from: "2025-01-01", to: "2026-01-02" }, ["from"]],
    [{ to: new Date().toISOString().slice(0, 10) }, ["to"]],
    [{ riskPerTrade: "3", maxDailyLoss: "2" }, ["riskPerTrade"]],
  ])("checks %j", (changes, expected) => {
    expect(errors(changes)).toEqual(expected)
  })

  it("allows the day that ended last in UTC, whatever the local time", () => {
    expect(lastDay(Date.parse("2026-03-01T00:00:00Z"))).toBe("2026-02-28")
    expect(lastDay(Date.parse("2026-02-28T23:59:59Z"))).toBe("2026-02-27")
  })

  it("moves the configuration between a bot and a backtest", () => {
    const { mode, ...bot } = botSettings({ ...newBotValues, name: "Bot", market: "ETH", takeProfitR: "" })
    const backtest = backtestSettings(fromBot({ mode, ...bot }))
    expect(backtest).toMatchObject(bot)
    const back = botValues(backtest)
    expect(back && botSettings(back)).toEqual({ mode, ...bot })
    expect(botValues(backtestSettings({ ...values, strategy: "regimeRouter" }))).toBeUndefined()
  })
})
