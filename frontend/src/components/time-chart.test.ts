import { expect, it } from "vitest"
import { scaleTicks } from "./time-chart"

it.each([[0, 0], [0, 23.8], [-3.2, 15.1], [-900, -850], [0, 0.004], [-1e6, 3e6]])("covers %d to %d with a few round values", (low, high) => {
  const ticks = scaleTicks(low, high)
  expect(ticks[0]).toBeLessThanOrEqual(low)
  expect(ticks.at(-1)).toBeGreaterThanOrEqual(high)
  expect(ticks.length).toBeGreaterThanOrEqual(2)
  expect(ticks.length).toBeLessThanOrEqual(6)
  expect([...new Set(ticks)].sort((a, b) => a - b)).toEqual(ticks)
})
