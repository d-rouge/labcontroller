import type { BotRisk, EmaAtrStrategy } from "@/api/generated/types.gen"
import type { Fact } from "./facts"
import { formatNumber, formatPercent } from "./format"

export const emaAtrFacts = (strategy: EmaAtrStrategy): Fact[] => [
  ["Periodo di ingresso", strategy.entryTimeframe],
  ["Periodo del trend", strategy.trendTimeframe],
  ["Media veloce", formatNumber(strategy.fastPeriod)],
  ["Media lenta", formatNumber(strategy.slowPeriod)],
  ["Media del segnale", formatNumber(strategy.signalPeriod)],
  ["ATR", formatNumber(strategy.atrPeriod)],
  ["Stop", `${formatNumber(strategy.stopAtrMultiple)} × ATR`],
  ["Obiettivo", strategy.takeProfitR === undefined ? "Nessuno" : `${formatNumber(strategy.takeProfitR)} × rischio`],
]

export const riskFacts = (risk: BotRisk): Fact[] => [
  ["Rischio per operazione", formatPercent(risk.riskPerTrade)],
  ["Perdita massima giornaliera", formatPercent(risk.maxDailyLoss)],
  ["Drawdown massimo", formatPercent(risk.maxDrawdown)],
  ["Operazioni al giorno", formatNumber(risk.maxDailyTrades)],
  ["Leva", `${formatNumber(risk.leverage)}×`],
]
