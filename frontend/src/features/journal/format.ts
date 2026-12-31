const day = new Intl.DateTimeFormat("it-IT", { dateStyle: "long", timeZone: "UTC" })

/** Formats a calendar day without moving it to another time zone. */
export const formatDay = (value: string) => day.format(new Date(`${value}T00:00:00Z`))
