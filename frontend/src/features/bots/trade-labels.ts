import type { BotTrade } from "@/api/generated/types.gen"

export const directionLabel = (direction: BotTrade["direction"]) => direction === "long" ? "Rialzo (long)" : "Ribasso (short)"

const reasons: Record<string, string> = {
  SIGNAL: "Segnale di ingresso",
  STOP: "Stop",
  TARGET: "Obiettivo",
  STRATEGY: "Segnale di uscita",
  RISK: "Limite di rischio",
  EMERGENCY: "Chiusura di emergenza",
  EXTERNAL: "Chiusura esterna",
  LIQUIDATION: "Liquidazione",
}

export const reasonLabel = (reason: string) => reasons[reason] ?? reason

export const kindLabel = { open: "Apertura", reduce: "Riduzione", close: "Chiusura" }
