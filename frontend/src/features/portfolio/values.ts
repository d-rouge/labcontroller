import type { AnalysisPeriod } from "@/api/generated/types.gen"
import { formatPercent } from "@/features/bots/format"

export const periods: Record<AnalysisPeriod, string> = {
  "7d": "Ultimi 7 giorni",
  "30d": "Ultimi 30 giorni",
  "90d": "Ultimi 90 giorni",
  "365d": "Ultimi 365 giorni",
  all: "Dall’inizio",
}

/** The part of a total, or zero when there is no total to compare with. */
export const share = (part: number, total: string) => Number(total) === 0 ? 0 : part / Number(total)

export const signedPercent = (fraction: number) => `${fraction > 0 ? "+" : ""}${formatPercent(fraction, 2)}`

export const botCount = (count: number) => count === 1 ? "1 bot" : `${count} bot`

const shortDay = new Intl.DateTimeFormat("it-IT", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" })
export const formatUtcDay = (time: number) => shortDay.format(time)
