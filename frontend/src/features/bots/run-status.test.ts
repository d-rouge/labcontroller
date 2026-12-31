import { describe, expect, it } from "vitest"
import type { BotRun } from "@/api/generated/types.gen"
import { HTTPError } from "@/api/http"
import { availableCommands, runStatus } from "./run-status"

const running: BotRun = { botId: "0".repeat(32), state: "running", desired: "running", responding: true, restarts: 0 }

describe("bot status", () => {
  it("never shows the last known state after a failed read", () => {
    expect(runStatus(running, new HTTPError(503, "controller_unavailable"))).toMatchObject({ label: "Irraggiungibile", tone: "problem" })
  })

  it("tells a silent bot from a working one", () => {
    expect(runStatus({ ...running, responding: false }, null).label).not.toBe(runStatus(running, null).label)
  })

  it("does not call a bot paused before it applies the pause", () => {
    expect(runStatus({ ...running, desired: "paused" }, null).label).not.toBe(runStatus({ ...running, state: "paused", desired: "paused" }, null).label)
  })

  it("explains why a running bot opens no positions, also for an unknown reason", () => {
    expect(runStatus({ ...running, entriesAllowed: false, entriesBlockedBy: "daily_loss_limit" }, null).detail).toContain("perdita massima")
    expect(runStatus({ ...running, entriesAllowed: false, entriesBlockedBy: "new_reason" }, null).detail).toContain("new_reason")
  })

  it("follows what the user asked for while the bot restarts", () => {
    expect(availableCommands({ ...running, state: "restarting", desired: "paused" })).toEqual(["resume", "stop"])
    expect(availableCommands({ ...running, state: "stopping", desired: "stopped" })).toEqual([])
    expect(availableCommands({ ...running, state: "failed" })).toEqual(["start"])
  })
})
