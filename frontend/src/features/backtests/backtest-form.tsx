import { revalidateLogic, useForm, useStore } from "@tanstack/react-form"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useEffect, useId, useMemo, useRef } from "react"
import type { Backtest } from "@/api/generated/types.gen"
import { FormField } from "@/components/form-field"
import { Button } from "@/components/ui/button"
import { NativeSelect } from "@/components/ui/native-select"
import { useSessionActivity } from "@/features/auth/use-session-activity"
import { marketsQuery } from "@/features/bots/queries"
import { emaAtrGroup, FieldSet, leverageHint, riskGroup, SettingField, type FieldSpec } from "@/features/bots/settings-fields"
import { backtestFormSchemaFor, backtestSettings, lastDay, type BacktestFormValues } from "./backtest-form-model"
import { backtestListKey, backtestQuery, createBacktest } from "./queries"
import { createError, strategies } from "./values"

type Spec = FieldSpec<Exclude<keyof BacktestFormValues, "strategy">>

const marketSpecs: Spec[] = [
  { name: "name", label: "Nome", kind: "text" },
  { name: "market", label: "Mercato", hint: "Per esempio BTC", kind: "text" },
  { name: "capitalUsd", label: "Capitale simulato (USD)" },
  { name: "from", label: "Dal giorno", kind: "date" },
  { name: "to", label: "Al giorno, compreso", hint: "Al più tardi ieri, in ora UTC", kind: "date" },
]

const routerSpecs: Spec[] = [
  { name: "stopScale", label: "Ampiezza dello stop", hint: "1 usa la distanza calcolata dalla strategia, 2 la raddoppia" },
]

const strategyHints: Record<string, string> = {
  emaAtrPullback: emaAtrGroup.hint,
  regimeRouter: "Riconosce se il mercato sale, scende o è laterale e applica regole diverse, su candele da 15 minuti.",
}

export function BacktestForm({ scope, initial, onCreated }: { scope: string; initial: BacktestFormValues; onCreated: (backtest: Backtest) => void }) {
  const client = useQueryClient()
  const extendSession = useSessionActivity()
  const element = useRef<HTMLFormElement>(null)
  const request = useRef<AbortController>(null)
  useEffect(() => () => request.current?.abort(), [])
  const { data: markets, error: marketsError } = useQuery(marketsQuery(scope))
  const schema = useMemo(() => backtestFormSchemaFor(markets), [markets])
  const marketList = useId()

  const create = useMutation({
    mutationFn: (values: BacktestFormValues) => {
      request.current = new AbortController()
      return createBacktest(backtestSettings(values), request.current.signal)
    },
    meta: { sessionScope: scope },
    onSuccess: (created) => {
      client.setQueryData(backtestQuery(scope, created.backtestId).queryKey, created)
      void client.invalidateQueries({ queryKey: backtestListKey(scope) })
      onCreated(created)
    },
  })
  const form = useForm({
    defaultValues: initial,
    validationLogic: revalidateLogic(),
    validators: { onDynamic: schema },
    onSubmit: ({ value }) => create.mutate(value),
  })
  const strategy = useStore(form.store, (state) => state.values.strategy)
  const market = useStore(form.store, (state) => state.values.market)
  const strategySpecs: Spec[] = strategy === "regimeRouter" ? routerSpecs : emaAtrGroup.fields
  const riskSpecs = useMemo(() => riskGroup.fields.map((spec) => (
    spec.name === "leverage" ? { ...spec, hint: leverageHint(markets, marketsError !== null, market) } : spec
  )), [markets, marketsError, market])

  async function submit() {
    if (create.isPending) return
    await form.handleSubmit()
    element.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus()
  }

  const fields = (specs: Spec[]) => specs.map((spec) => (
    <form.Field key={spec.name} name={spec.name}>
      {(field) => (
        <SettingField spec={spec} field={field} list={spec.name === "market" ? marketList : undefined} max={spec.kind === "date" ? lastDay() : undefined} />
      )}
    </form.Field>
  ))

  return (
    <form ref={element} noValidate aria-busy={create.isPending} className="mt-8 space-y-10" onInput={extendSession}
      onSubmit={(event) => { event.preventDefault(); void submit() }}>
      <FieldSet title="Mercato e periodo" hint="La simulazione usa i prezzi e il funding storici di Lighter." disabled={create.isPending}>
        {fields(marketSpecs)}
      </FieldSet>
      <FieldSet title="Strategia" hint={strategyHints[strategy] ?? ""} disabled={create.isPending}>
        <form.Field name="strategy">
          {(field) => (
            <FormField label="Tipo">
              {(control) => (
                <NativeSelect {...control} name={field.name} value={field.state.value} onBlur={field.handleBlur}
                  onChange={(event) => field.handleChange(event.target.value)} className="bg-card">
                  {Object.entries(strategies).map(([kind, { name, use }]) => <option key={kind} value={kind}>{name} ({use.toLowerCase()})</option>)}
                </NativeSelect>
              )}
            </FormField>
          )}
        </form.Field>
        {fields(strategySpecs)}
      </FieldSet>
      <FieldSet title={riskGroup.title} hint={riskGroup.hint} disabled={create.isPending}>{fields(riskSpecs)}</FieldSet>
      <datalist id={marketList}>{markets?.items.map((item) => <option key={item.market} value={item.market} />)}</datalist>
      {create.isError && (
        <p role="alert" className="rounded-lg border border-destructive/25 bg-card p-4 text-sm text-destructive">{createError(create.error)}</p>
      )}
      <Button type="submit" disabled={create.isPending} className="h-11 px-5">{create.isPending ? "Invio…" : "Avvia backtest"}</Button>
    </form>
  )
}
