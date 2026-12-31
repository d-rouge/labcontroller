import type { ReactNode } from "react"
import type { MarketList } from "@/api/generated/types.gen"
import { FormField } from "@/components/form-field"
import { Input } from "@/components/ui/input"
import { NativeSelect } from "@/components/ui/native-select"
import { modes } from "@/features/portfolio/modes"
import { findMarket, timeframes, type BotFormValues } from "./bot-form-model"

// The parts that a bot and a backtest have in common.

type Kind = "text" | "timeframe" | "date"
export type FieldSpec<Name extends string> = { name: Name; label: string; hint?: string; kind?: Kind; optional?: boolean }
export type FieldGroup<Name extends string> = { title: string; hint: string; fields: FieldSpec<Name>[] }

export const emaAtrGroup: FieldGroup<keyof BotFormValues> = {
  title: "Strategia EMA/ATR",
  hint: "Segue il trend sul periodo più lungo ed entra sui ritracciamenti del periodo più breve.",
  fields: [
    { name: "entryTimeframe", label: "Periodo di ingresso", kind: "timeframe" },
    { name: "trendTimeframe", label: "Periodo del trend", kind: "timeframe" },
    { name: "fastPeriod", label: "Media veloce (candele)" },
    { name: "slowPeriod", label: "Media lenta (candele)" },
    { name: "signalPeriod", label: "Media del segnale (candele)" },
    { name: "atrPeriod", label: "ATR (candele)" },
    { name: "stopAtrMultiple", label: "Stop (multiplo dell’ATR)" },
    { name: "takeProfitR", label: "Obiettivo (multiplo del rischio)", hint: "Lascia vuoto per non averne uno", optional: true },
  ],
}

export const riskGroup: FieldGroup<keyof BotFormValues> = {
  title: "Limiti di rischio",
  hint: "Le percentuali si riferiscono al capitale. Il giorno segue l’ora UTC.",
  fields: [
    { name: "riskPerTrade", label: "Rischio per operazione (%)" },
    { name: "maxDailyLoss", label: "Perdita massima giornaliera (%)" },
    { name: "maxDrawdown", label: "Drawdown massimo (%)", hint: "Calo dal saldo più alto" },
    { name: "maxDailyTrades", label: "Operazioni al giorno" },
    { name: "leverage", label: "Leva" },
  ],
}

export function leverageHint(markets: MarketList | undefined, failed: boolean, market: string, venueName = modes.paper.venue) {
  const venue = findMarket(markets, market)
  if (venue) return `Al massimo ${venue.maxLeverage} per ${venue.market} su ${venueName}`
  return failed ? `Il massimo di ${venueName} non è disponibile ora. Sarà controllato all’avvio` : "Il massimo dipende dal mercato"
}

export function FieldSet({ title, hint, disabled, children }: { title: string; hint: string; disabled: boolean; children: ReactNode }) {
  return (
    <fieldset disabled={disabled} className="min-w-0 border-t border-border pt-6">
      <legend className="float-left text-lg font-semibold">{title}</legend>
      <p className="clear-both pt-1 text-sm text-muted-foreground">{hint}</p>
      <div className="mt-5 grid items-start gap-5 sm:grid-cols-2 lg:grid-cols-3">{children}</div>
    </fieldset>
  )
}

type FormValue = {
  name: string
  state: { value: string; meta: { errors: ({ message: string } | undefined)[] } }
  handleBlur: () => void
  handleChange: (value: string) => void
}

export function SettingField<Name extends string>({ spec: { name, label, hint, kind, optional }, field, list, max }: {
  spec: FieldSpec<Name>
  field: FormValue
  list?: string
  max?: string
}) {
  const shared = {
    name, value: field.state.value, onBlur: field.handleBlur, required: !optional,
    onChange: (event: { target: { value: string } }) => field.handleChange(event.target.value),
  }
  return (
    <FormField label={label} hint={hint} error={field.state.meta.errors[0]?.message}>
      {(control) => kind === "timeframe" ? (
        <NativeSelect {...control} {...shared} className="bg-card">
          {timeframes.map((timeframe) => <option key={timeframe}>{timeframe}</option>)}
        </NativeSelect>
      ) : (
        <Input {...control} {...shared} type={kind === "date" ? "date" : "text"} max={max}
          inputMode={kind === undefined ? "decimal" : undefined} autoComplete="off" list={list} spellCheck={false} className="h-11 bg-card px-3" />
      )}
    </FormField>
  )
}
