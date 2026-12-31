import { z } from "zod"
import type { BotMode, BotRisk, BotSettings, EmaAtrStrategy, ExchangeAccountList, MarketList } from "@/api/generated/types.gen"
import { zBotMode, zBotSettings, zTimeframe } from "@/api/generated/zod.gen"
import { findAccount } from "@/features/exchange/model"
import { modes } from "@/features/portfolio/modes"

export const timeframes = zTimeframe.options

const timeframeMinutes = { "1m": 1, "5m": 5, "15m": 15, "30m": 30, "1h": 60, "4h": 240, "1d": 1440 }

// Fields hold what the user typed. Percentages are shown as 0,5 and sent as the fraction 0.005.
export const newBotValues = {
  name: "",
  mode: "paper" as string,
  accountId: "",
  keyId: "",
  market: "",
  capitalUsd: "1000",
  entryTimeframe: "5m",
  trendTimeframe: "15m",
  fastPeriod: "20",
  slowPeriod: "50",
  signalPeriod: "9",
  atrPeriod: "14",
  stopAtrMultiple: "1,2",
  takeProfitR: "1,5",
  riskPerTrade: "0,5",
  maxDailyLoss: "2",
  maxDrawdown: "5",
  maxDailyTrades: "4",
  leverage: "1",
}

export type BotFormValues = typeof newBotValues

export const text = (value: number) => String(value).replace(".", ",")
const percent = (fraction: number) => text(Math.round(fraction * 1e6) / 1e4)

export const capitalValue = (amount: string) => amount.replace(/\.0+$/, "").replace(".", ",")

export function emaAtrValues(strategy: EmaAtrStrategy) {
  return {
    entryTimeframe: strategy.entryTimeframe,
    trendTimeframe: strategy.trendTimeframe,
    fastPeriod: text(strategy.fastPeriod),
    slowPeriod: text(strategy.slowPeriod),
    signalPeriod: text(strategy.signalPeriod),
    atrPeriod: text(strategy.atrPeriod),
    stopAtrMultiple: text(strategy.stopAtrMultiple),
    takeProfitR: strategy.takeProfitR === undefined ? "" : text(strategy.takeProfitR),
  }
}

export function riskValues(risk: BotRisk) {
  return {
    riskPerTrade: percent(risk.riskPerTrade),
    maxDailyLoss: percent(risk.maxDailyLoss),
    maxDrawdown: percent(risk.maxDrawdown),
    maxDailyTrades: text(risk.maxDailyTrades),
    leverage: text(risk.leverage),
  }
}

export function botFormValues({ name, mode = "paper", exchange, market, capitalUsd, strategy, risk }: Omit<BotSettings, "mode"> & { mode?: BotMode }): BotFormValues {
  return {
    name, mode, accountId: exchange?.accountId ?? "", keyId: exchange?.keyId ?? "", market, capitalUsd: capitalValue(capitalUsd),
    ...emaAtrValues(strategy), ...riskValues(risk),
  }
}

function numeric(pattern: RegExp, min: number, max: number, message: string) {
  return z.string().trim().transform((raw, context) => {
    const value = Number(raw.replace(",", "."))
    if (pattern.test(raw) && value >= min && value <= max) return value
    context.addIssue({ code: "custom", message })
    return z.NEVER
  })
}

const integer = (min: number, max: number) =>
  numeric(/^\d{1,6}$/, min, max, `Inserisci un numero intero tra ${min} e ${max}.`)
export const decimal = (min: number, max: number) =>
  numeric(/^\d{1,6}([.,]\d{1,4})?$/, min, max, `Inserisci un numero tra ${text(min)} e ${text(max)}.`)
const percentage = numeric(/^\d{1,3}([.,]\d{1,4})?$/, 0.01, 100, "Inserisci una percentuale tra 0,01 e 100.")
  .transform((value) => Math.round(value * 1e4) / 1e6)
// The upper bound is only the range of the number in the contract, not a limit on risk.
const count = numeric(/^\d{1,10}$/, 1, 2 ** 31 - 1, "Inserisci un numero intero a partire da 1.")

// The ranges match the API contract, which checks them again.

export const marketFields = {
  name: z.string().trim().refine((value) => zBotSettings.shape.name.safeParse(value).success, "Inserisci un nome di al massimo 64 caratteri."),
  market: z.string().trim().toUpperCase().refine((value) => zBotSettings.shape.market.safeParse(value).success, "Inserisci il simbolo del mercato, per esempio BTC."),
  capitalUsd: z.string().trim().transform((value) => value.replace(",", "."))
    .refine((value) => zBotSettings.shape.capitalUsd.safeParse(value).success && Number(value) > 0,
      "Inserisci un importo maggiore di zero senza separatori delle migliaia, per esempio 1000 o 1000,50."),
}

export const emaAtrFields = {
  entryTimeframe: zTimeframe,
  trendTimeframe: zTimeframe,
  fastPeriod: integer(2, 49),
  slowPeriod: integer(3, 200),
  signalPeriod: integer(2, 100),
  atrPeriod: integer(2, 100),
  stopAtrMultiple: decimal(0.01, 100),
  takeProfitR: z.union([z.string().trim().length(0).transform(() => undefined), decimal(0.01, 100)], "Inserisci un numero tra 0,01 e 100, oppure lascia vuoto."),
}

export const riskFields = {
  riskPerTrade: percentage,
  maxDailyLoss: percentage,
  maxDrawdown: percentage,
  maxDailyTrades: count,
  leverage: count,
}

type EmaAtr = z.output<z.ZodObject<typeof emaAtrFields>>
type Risk = z.output<z.ZodObject<typeof riskFields>>

export function checkEmaAtr(values: EmaAtr, context: z.RefinementCtx) {
  const entry = timeframeMinutes[values.entryTimeframe], trend = timeframeMinutes[values.trendTimeframe]
  if (trend <= entry || trend % entry !== 0) {
    context.addIssue({ code: "custom", path: ["trendTimeframe"], message: "Scegli un periodo più lungo di quello di ingresso." })
  }
  if (values.slowPeriod <= values.fastPeriod) {
    context.addIssue({ code: "custom", path: ["slowPeriod"], message: "La media lenta deve avere un periodo maggiore della veloce." })
  }
}

export function checkRisk(values: Risk, context: z.RefinementCtx) {
  if (values.riskPerTrade > values.maxDailyLoss) {
    context.addIssue({ code: "custom", path: ["riskPerTrade"], message: "Non può superare la perdita massima giornaliera." })
  }
}

/** Checks the rules of the venue. Without a reading there is nothing to check here, and the controller checks again. */
export const checkVenue = (markets: MarketList | undefined, venueName = modes.paper.venue) =>
  ({ market, leverage }: { market: string; leverage: number }, context: z.RefinementCtx) => {
    if (!markets) return
    const venue = findMarket(markets, market)
    if (!venue) {
      context.addIssue({ code: "custom", path: ["market"], message: `${venueName} non ha un mercato ${market} attivo.` })
    } else if (leverage > venue.maxLeverage) {
      context.addIssue({ code: "custom", path: ["leverage"], message: `Per ${market} ${venueName} consente al massimo ${venue.maxLeverage}.` })
    }
  }

const exchangeFields = { mode: zBotMode, accountId: z.string(), keyId: z.string() }

export const botFormSchema = z.object({ ...exchangeFields, ...marketFields, ...emaAtrFields, ...riskFields }).superRefine((values, context) => {
  if (values.mode === "testnet") {
    if (!values.accountId) context.addIssue({ code: "custom", path: ["accountId"], message: "Scegli il conto su cui lavora il bot." })
    else if (!values.keyId) context.addIssue({ code: "custom", path: ["keyId"], message: "Scegli una chiave solo per questo bot." })
  }
  checkEmaAtr(values, context)
  checkRisk(values, context)
})

/** Adds the rules of the venue and of the saved accounts. What could not be read is not checked here, but when the bot starts. */
export const botFormSchemaFor = (markets: MarketList | undefined, accounts?: ExchangeAccountList) => botFormSchema.superRefine((values, context) => {
  const { mode, accountId, keyId } = values
  if (mode === "testnet" && accounts && accountId) {
    const account = findAccount(accounts, accountId)
    if (!account) {
      context.addIssue({ code: "custom", path: ["accountId"], message: "Questo conto non esiste più. Scegline un altro." })
    } else if (keyId && !account.keys.some((key) => key.keyId === keyId)) {
      context.addIssue({ code: "custom", path: ["keyId"], message: "Questa chiave non esiste più. Scegline un’altra." })
    }
  }
  checkVenue(markets, modes[mode].venue)(values, context)
})

export function findMarket(markets: MarketList | undefined, market: string) {
  const symbol = market.trim().toUpperCase()
  return markets?.items.find((item) => item.market.toUpperCase() === symbol)
}

export function emaAtrStrategy({ takeProfitR, ...strategy }: EmaAtr): EmaAtrStrategy {
  return { kind: "emaAtrPullback", ...strategy, ...(takeProfitR === undefined ? {} : { takeProfitR }) }
}

export function botSettings(values: BotFormValues): BotSettings {
  const {
    name, mode, accountId, keyId, market, capitalUsd, riskPerTrade, maxDailyLoss, maxDrawdown, maxDailyTrades, leverage, ...strategy
  } = botFormSchema.parse(values)
  return {
    name, mode, market, capitalUsd, strategy: emaAtrStrategy(strategy),
    ...(mode === "testnet" ? { exchange: { accountId, keyId } } : {}),
    risk: { riskPerTrade, maxDailyLoss, maxDrawdown, maxDailyTrades, leverage },
  }
}
