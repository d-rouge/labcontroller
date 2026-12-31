const usd = new Intl.NumberFormat("it-IT", { style: "currency", currency: "USD", useGrouping: "always" })
const signedUsd = new Intl.NumberFormat("it-IT", { style: "currency", currency: "USD", useGrouping: "always", signDisplay: "exceptZero" })
const price = new Intl.NumberFormat("it-IT", { maximumFractionDigits: 8, useGrouping: "always" })
const decimal = new Intl.NumberFormat("it-IT", { maximumFractionDigits: 6 })
const day = new Intl.DateTimeFormat("it-IT", { dateStyle: "medium", timeZone: "UTC" })
const dateTime = new Intl.DateTimeFormat("it-IT", { dateStyle: "medium", timeStyle: "short" })
const averagePrice = new Intl.NumberFormat("it-IT", { maximumFractionDigits: 2, maximumSignificantDigits: 6, roundingPriority: "morePrecision" })

// The contract limits capital to 14 digits, which a number represents exactly to the cent.
export const formatUsd = (amount: string) => usd.format(Number(amount))
export const formatSignedUsd = (amount: string) => signedUsd.format(Number(amount))
export const formatPrice = (value: string) => price.format(Number(value))
/** An average or simulated price can have more decimals than the market quotes. */
export const formatAveragePrice = (value: string) => averagePrice.format(Number(value))
export const formatNumber = (value: number) => decimal.format(value)
export const formatPercent = (fraction: number, digits = 4) =>
  new Intl.NumberFormat("it-IT", { style: "percent", maximumFractionDigits: digits }).format(fraction)
export const formatDateTime = (value: string) => dateTime.format(new Date(value))
export const formatDay = (value: string) => day.format(new Date(value))
