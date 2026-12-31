const usd = new Intl.NumberFormat("it-IT", { style: "currency", currency: "USD", useGrouping: "always" })
const decimal = new Intl.NumberFormat("it-IT", { maximumFractionDigits: 6 })
const percent = new Intl.NumberFormat("it-IT", { style: "percent", maximumFractionDigits: 4 })
const dateTime = new Intl.DateTimeFormat("it-IT", { dateStyle: "medium", timeStyle: "short" })

// The contract limits capital to 14 digits, which a number represents exactly to the cent.
export const formatUsd = (amount: string) => usd.format(Number(amount))
export const formatNumber = (value: number) => decimal.format(value)
export const formatPercent = (fraction: number) => percent.format(fraction)
export const formatDateTime = (value: string) => dateTime.format(new Date(value))
