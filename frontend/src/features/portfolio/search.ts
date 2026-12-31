import type { AnalysisPeriod, BotMode } from "@/api/generated/types.gen"
import { zAnalysisPeriod, zBotMode, zResourceId } from "@/api/generated/zod.gen"

export type AnalysisSearch = { mode?: BotMode; period?: AnalysisPeriod; botId?: string }

/** Keeps the valid search parameters and drops the others, including empty form fields. */
export function analysisSearch(input: Record<string, unknown>): AnalysisSearch {
  const mode = zBotMode.safeParse(input.mode)
  const period = zAnalysisPeriod.safeParse(input.period)
  const botId = zResourceId.safeParse(input.botId)
  return {
    ...(mode.success && { mode: mode.data }),
    ...(period.success && { period: period.data }),
    ...(botId.success && { botId: botId.data }),
  }
}
