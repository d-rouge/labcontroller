import { describe, expect, it } from "vitest"
import { zBotSettings } from "@/api/generated/zod.gen"
import { botFormSchema, botFormSchemaFor, botFormValues, botSettings, newBotValues, type BotFormValues } from "./bot-form-model"

const values: BotFormValues = { ...newBotValues, name: " Pullback ", market: "btc" }

function errors(changes: Partial<BotFormValues>) {
  const result = botFormSchema.safeParse({ ...values, ...changes })
  return result.success ? [] : result.error.issues.map((issue) => issue.path.join("."))
}

describe("bot form", () => {
  it("turns the initial values into settings the API accepts", () => {
    const settings = botSettings(values)
    expect(zBotSettings.safeParse(settings).success).toBe(true)
    expect(settings).toMatchObject({ name: "Pullback", market: "BTC", risk: { riskPerTrade: 0.005, maxDailyLoss: 0.02 } })
  })

  it("accepts a decimal comma or point without rounding errors", () => {
    expect(botSettings({ ...values, riskPerTrade: "0,7", maxDrawdown: "0.57", capitalUsd: "1000,5" })).toMatchObject({
      capitalUsd: "1000.5", risk: { riskPerTrade: 0.007, maxDrawdown: 0.0057 },
    })
  })

  it("sets no limits of its own on risk", () => {
    const settings = botSettings({ ...values, riskPerTrade: "100", maxDailyLoss: "100", maxDrawdown: "100", maxDailyTrades: "5000", leverage: "125" })
    expect(zBotSettings.safeParse(settings).success).toBe(true)
    expect(settings.risk).toEqual({ riskPerTrade: 1, maxDailyLoss: 1, maxDrawdown: 1, maxDailyTrades: 5000, leverage: 125 })
  })

  it("shows saved settings again without changing them", () => {
    const settings = botSettings({ ...values, riskPerTrade: "0,7", takeProfitR: "" })
    expect(settings.strategy).not.toHaveProperty("takeProfitR")
    expect(botSettings(botFormValues(settings))).toEqual(settings)
  })

  it.each<[Partial<BotFormValues>, string]>([
    [{ name: "  " }, "name"],
    [{ market: "BTC/USD" }, "market"],
    [{ capitalUsd: "1.000" }, "capitalUsd"],
    [{ capitalUsd: "0" }, "capitalUsd"],
    [{ fastPeriod: "2,5" }, "fastPeriod"],
    [{ fastPeriod: "" }, "fastPeriod"],
    [{ takeProfitR: "abc" }, "takeProfitR"],
    [{ leverage: "0" }, "leverage"],
    [{ maxDrawdown: "100,5" }, "maxDrawdown"],
    [{ slowPeriod: "20" }, "slowPeriod"],
    [{ trendTimeframe: "5m" }, "trendTimeframe"],
    [{ riskPerTrade: "3" }, "riskPerTrade"],
  ])("rejects %o", (changes, field) => {
    expect(errors(changes)).toEqual([field])
  })

  it("asks for an account and a key only when the bot trades on an exchange", () => {
    const accountId = "a".repeat(32), keyId = "b".repeat(32)
    expect(errors({ mode: "testnet" })).toEqual(["accountId"])
    expect(errors({ mode: "testnet", accountId })).toEqual(["keyId"])
    const settings = botSettings({ ...values, mode: "testnet", accountId, keyId })
    expect(zBotSettings.parse(settings).exchange).toEqual({ accountId, keyId })
    expect(botSettings(botFormValues(settings))).toEqual(settings)
    expect(botSettings({ ...values, mode: "paper", accountId, keyId })).not.toHaveProperty("exchange")

    const accounts = { enabled: true, items: [{
      accountId, name: "Prova", venue: "hyperliquid" as const, network: "testnet" as const, address: `0x${"1".repeat(40)}`, createdAt: "2026-12-31T19:50:00Z", keys: [],
    }] }
    const issues = botFormSchemaFor(undefined, accounts).safeParse({ ...values, mode: "testnet", accountId, keyId }).error?.issues
    expect(issues?.map((issue) => issue.path.join("."))).toEqual(["keyId"])
  })

  it("takes the highest leverage and the known markets from the venue", () => {
    const venue = { readAt: "2026-12-31T19:50:00Z", items: [{ market: "BTC", maxLeverage: 50 }] }
    const issues = (changes: Partial<BotFormValues>, markets?: typeof venue) =>
      botFormSchemaFor(markets).safeParse({ ...values, ...changes }).error?.issues.map((issue) => issue.path.join(".")) ?? []
    expect(issues({ leverage: "50" }, venue)).toEqual([])
    expect(issues({ leverage: "51" }, venue)).toEqual(["leverage"])
    expect(issues({ market: "NOPE" }, venue)).toEqual(["market"])
    expect(issues({ market: "NOPE", leverage: "51" })).toEqual([])
  })
})
