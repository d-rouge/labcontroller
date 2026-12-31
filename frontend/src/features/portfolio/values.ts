import { formatPercent } from "@/features/bots/format"

/** The part of a total, or zero when there is no total to compare with. */
export const share = (part: number, total: string) => Number(total) === 0 ? 0 : part / Number(total)

export const signedPercent = (fraction: number) => `${fraction > 0 ? "+" : ""}${formatPercent(fraction, 2)}`

export const botCount = (count: number) => count === 1 ? "1 bot" : `${count} bot`

const shortDay = new Intl.DateTimeFormat("it-IT", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" })
export const formatUtcDay = (time: number) => shortDay.format(time)
