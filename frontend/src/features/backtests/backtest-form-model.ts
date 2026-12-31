import { z } from "zod"
import type { BacktestSettings, BotSettings, MarketList } from "@/api/generated/types.gen"
import {
  botFormSchema, botFormValues, capitalValue, checkEmaAtr, checkRisk, checkVenue, decimal, emaAtrFields, emaAtrStrategy, emaAtrValues,
  marketFields, newBotValues, riskFields, riskValues, text,
} from "@/features/bots/bot-form-model"

const dayLength = 24 * 60 * 60 * 1000
const maxDays = 366

/** Lighter's data of a day are complete after its end, in UTC. */
export const lastDay = (now = Date.now()) => new Date(now - dayLength).toISOString().slice(0, 10)

export function newBacktestValues() {
  const to = lastDay()
  return {
    ...newBotValues,
    strategy: "emaAtrPullback",
    stopScale: "1",
    from: new Date(Date.parse(to) - 29 * dayLength).toISOString().slice(0, 10),
    to,
  }
}

export type BacktestFormValues = ReturnType<typeof newBacktestValues>

export function fromBacktest({ strategy, risk, ...settings }: BacktestSettings): BacktestFormValues {
  return {
    ...newBacktestValues(), ...settings, ...riskValues(risk),
    capitalUsd: capitalValue(settings.capitalUsd), strategy: strategy.kind,
    ...(strategy.kind === "regimeRouter" ? { stopScale: text(strategy.stopScale) } : emaAtrValues(strategy)),
  }
}

export const fromBot = (settings: BotSettings): BacktestFormValues => ({ ...newBacktestValues(), ...botFormValues(settings) })

const shared = { ...marketFields, ...riskFields, from: z.string(), to: z.string() }

function checkPeriod({ from, to }: { from: string; to: string }, context: z.RefinementCtx) {
  const valid = (day: string) => z.iso.date().safeParse(day).success
  if (!valid(from)) context.addIssue({ code: "custom", path: ["from"], message: "Inserisci una data." })
  if (!valid(to)) {
    context.addIssue({ code: "custom", path: ["to"], message: "Inserisci una data." })
  } else if (to > lastDay()) {
    context.addIssue({ code: "custom", path: ["to"], message: "Scegli al più tardi ieri, in ora UTC." })
  } else if (valid(from) && from > to) {
    context.addIssue({ code: "custom", path: ["to"], message: "Scegli un giorno non precedente all’inizio." })
  } else if (valid(from) && (Date.parse(to) - Date.parse(from)) / dayLength >= maxDays) {
    context.addIssue({ code: "custom", path: ["from"], message: `Il periodo può durare al massimo ${maxDays} giorni.` })
  }
}

const emaAtrSchema = z.object({ strategy: z.literal("emaAtrPullback"), ...shared, ...emaAtrFields }).superRefine((values, context) => {
  checkPeriod(values, context)
  checkEmaAtr(values, context)
  checkRisk(values, context)
})

const routerSchema = z.object({ strategy: z.literal("regimeRouter"), ...shared, stopScale: decimal(0.1, 10) }).superRefine((values, context) => {
  checkPeriod(values, context)
  checkRisk(values, context)
})

/** Checks only the fields of the chosen strategy, because the others are hidden. */
export const backtestFormSchema = z.discriminatedUnion("strategy", [emaAtrSchema, routerSchema])

// The step in front only declares that the fields arrive as text.
export const backtestFormSchemaFor = (markets: MarketList | undefined) =>
  z.preprocess((values: BacktestFormValues) => values, backtestFormSchema.superRefine(checkVenue(markets)))

export function backtestSettings(values: BacktestFormValues): BacktestSettings {
  const parsed = backtestFormSchema.parse(values)
  const { name, market, capitalUsd, from, to, riskPerTrade, maxDailyLoss, maxDrawdown, maxDailyTrades, leverage } = parsed
  return {
    name, market, capitalUsd, from, to,
    strategy: parsed.strategy === "regimeRouter" ? { kind: "regimeRouter", stopScale: parsed.stopScale } : emaAtrStrategy({
      entryTimeframe: parsed.entryTimeframe, trendTimeframe: parsed.trendTimeframe, fastPeriod: parsed.fastPeriod, slowPeriod: parsed.slowPeriod,
      signalPeriod: parsed.signalPeriod, atrPeriod: parsed.atrPeriod, stopAtrMultiple: parsed.stopAtrMultiple, takeProfitR: parsed.takeProfitR,
    }),
    risk: { riskPerTrade, maxDailyLoss, maxDrawdown, maxDailyTrades, leverage },
  }
}

/** The values of a bot with the settings of a backtest, when its strategy can run in one. */
export function botValues(settings: BacktestSettings) {
  const { strategy } = settings
  if (strategy.kind !== "emaAtrPullback") return undefined
  const values = botFormValues({ ...settings, strategy })
  return botFormSchema.safeParse(values).success ? values : undefined
}
