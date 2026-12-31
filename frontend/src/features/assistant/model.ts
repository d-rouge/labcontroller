import type {
  AssistantAnswer, AssistantChoiceWritable, AssistantExchange, AssistantService, AssistantSettings, AssistantSource,
} from "@/api/generated/types.gen"
import { formatDay } from "@/features/journal/format"
import { modes } from "@/features/portfolio/modes"
import { periods } from "@/features/portfolio/values"

export type Exchange = { id: string; question: string; answer?: AssistantAnswer; error?: unknown }

const maxExchanges = 6
const maxAnswer = 8000

export const isPending = ({ answer, error }: Exchange) => answer === undefined && error === undefined

/** The answered questions that go with a new one, as many as the contract accepts. */
export function history(exchanges: Exchange[]): AssistantExchange[] {
  return exchanges
    .flatMap(({ question, answer }) => answer ? [{ question, answer: answer.answer.slice(0, maxAnswer) }] : [])
    .slice(-maxExchanges)
}

export type Part = { text: string } | { source: AssistantSource }
export type Block = { list: boolean; lines: Part[][] }

/** Splits an answer into paragraphs and lists, and its marks such as [2] into references to the sources. */
export function answerBlocks({ answer, sources }: AssistantAnswer): Block[] {
  const blocks: Block[] = []
  for (const line of answer.split("\n").map((text) => text.trim()).filter(Boolean)) {
    const item = /^[-•*]\s+(.*)$/.exec(line)?.[1]
    const parts = lineParts(item ?? line, sources)
    const last = blocks.at(-1)
    if (item !== undefined && last?.list) last.lines.push(parts)
    else blocks.push({ list: item !== undefined, lines: [parts] })
  }
  return blocks
}

function lineParts(line: string, sources: AssistantSource[]): Part[] {
  // The model is asked for plain text, but it may still emphasize a word.
  const plain = line.replace(/\*\*(.+?)\*\*/g, "$1")
  return plain.split(/(\[\d+\])/).filter(Boolean).map((text) => {
    const source = sources.find(({ number }) => text === `[${number}]`)
    return source ? { source } : { text }
  })
}

export const citesSources = (answer: AssistantAnswer) =>
  answerBlocks(answer).some(({ lines }) => lines.some((parts) => parts.some((part) => "source" in part)))

/** Says what was read, with its filters. */
export function sourceLabel({ kind, mode, period, botName, entryTitle, backtestName, text, tag, from, to }: AssistantSource) {
  const about = botName && `bot ${botName}`
  const details: Record<AssistantSource["kind"], (string | undefined | false)[]> = {
    portfolio: ["Portafoglio"],
    analysis: ["Analisi", mode && modes[mode].label.toLowerCase(), period && periods[period].toLowerCase(), about],
    bots: ["Configurazione dei bot"],
    trades: ["Operazioni", about],
    backtests: ["Backtest"],
    backtestTrades: ["Operazioni simulate", backtestName && `backtest ${backtestName}`],
    journal: ["Note del journal", text && `testo “${text}”`, tag && `etichetta ${tag}`, from && `dal ${formatDay(from)}`, to && `al ${formatDay(to)}`, about],
    journalEntry: ["Nota del journal", entryTitle],
  }
  return details[kind].filter(Boolean).join(", ")
}

export type SettingsValues = { service: AssistantService; model: string; dailyQuestions: string; apiKey: string }
export type SettingsErrors = Partial<Record<keyof SettingsValues, string>>

export function initialSettings({ current, services }: AssistantSettings): SettingsValues {
  const first = services[0]
  return {
    service: current?.service ?? first?.service ?? "openai",
    model: current?.model ?? first?.models[0] ?? "",
    dailyQuestions: String(current?.dailyQuestions ?? 30),
    apiKey: "",
  }
}

export function checkSettings({ model, dailyQuestions, apiKey }: SettingsValues, keepsKey: boolean): SettingsErrors {
  const errors: SettingsErrors = {}
  const key = apiKey.trim()
  if (!key && !keepsKey) errors.apiKey = "Inserisci la chiave API."
  else if (key && !/^[!-~]{8,500}$/.test(key)) errors.apiKey = "La chiave non è valida. Copiala di nuovo dal sito del fornitore."
  if (!/^[a-z0-9][a-z0-9._:-]{0,99}$/.test(model.trim())) errors.model = "Scrivi il nome del modello come lo indica il fornitore."
  if (!/^\d{1,4}$/.test(dailyQuestions.trim()) || Number(dailyQuestions) < 1 || Number(dailyQuestions) > 1000) errors.dailyQuestions = "Inserisci un numero intero da 1 a 1000."
  return errors
}

export function settingsChoice({ service, model, dailyQuestions, apiKey }: SettingsValues): AssistantChoiceWritable {
  const key = apiKey.trim()
  return { service, model: model.trim(), dailyQuestions: Number(dailyQuestions), ...(key && { apiKey: key }) }
}
