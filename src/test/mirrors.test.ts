import goSource from "../../internal/actions/mirrors.go?raw"
import { describe, expect, it } from "vitest"
import { applyJobEvent } from "@/lib/jobs-reducer"
import { isMirrorFailure, refreshMirrorsCommands, syncCommands, MIRRORLIST_BACKUP } from "@/lib/mirrors"
import type { Batch, DistroInfo } from "@/lib/types"

const distro = (id: string, family?: DistroInfo["family"]): DistroInfo => ({
  id,
  name: id,
  pretty_name: id,
  preferred_manager: "",
  family,
  managers: [],
})

const stale = [
  "$ sudo pacman -S --needed --noconfirm blender",
  "error: failed retrieving file 'blender-17:5.3.0-1-x86_64.pkg.tar.zst' from mirror.4v1.in : The requested URL returned error: 404",
  "error: failed to commit transaction (failed to retrieve some files)",
]

describe("isMirrorFailure", () => {
  it("spots download failures from every manager", () => {
    expect(isMirrorFailure(stale)).toBe(true)
    expect(isMirrorFailure(["E: Failed to fetch http://deb.debian.org/x.deb  404  Not Found"])).toBe(true)
    expect(isMirrorFailure(["Error: Failed to download metadata for repo 'fedora'"])).toBe(true)
    expect(isMirrorFailure(["Download (curl) error for 'https://download.opensuse.org/x'"])).toBe(true)
  })

  it("ignores failures a sync cannot fix", () => {
    expect(isMirrorFailure([])).toBe(false)
    expect(isMirrorFailure(["error: target not found: blendr"])).toBe(false)
    expect(isMirrorFailure(["E: Unable to locate package blendr"])).toBe(false)
  })
})

describe("syncCommands", () => {
  it("never makes a partial upgrade on Arch", () => {
    for (const m of ["pacman", "aur", "yay", "paru"]) expect(syncCommands(m)).toEqual(["sudo pacman -Syu --noconfirm"])
  })
  it("has nothing for managers without a mirror index", () => {
    expect(syncCommands("flatpak")).toEqual([])
    expect(syncCommands(undefined)).toEqual([])
  })
})

describe("refreshMirrorsCommands", () => {
  it("backs up and ranks the Arch mirrorlist", () => {
    const [cmd] = refreshMirrorsCommands(distro("arch", "arch"))
    expect(cmd).toMatch(/^sudo sh -c '/)
    expect(cmd).toContain(MIRRORLIST_BACKUP)
    expect(cmd).toContain("reflector")
  })
  it("matches the TUI's script exactly", () => {
    const raw = goSource.match(/const archMirrors = (`[\s\S]*?'`)/)![1]
    const script = raw.replace(/` \+ MirrorlistBackup \+ `/g, MIRRORLIST_BACKUP).slice(1, -1)
    expect(refreshMirrorsCommands(distro("arch", "arch"))[0]).toBe(script)
  })
  it("leaves apt mirrors alone", () => {
    expect(refreshMirrorsCommands(distro("ubuntu", "debian"))).toEqual([])
  })
})

describe("applyJobEvent with a mirror failure", () => {
  it("flags the job and explains it", () => {
    let b: Batch = {
      id: "b",
      action: "install",
      done: false,
      startedAt: 0,
      jobs: [{ id: "blender", name: "Blender", action: "install", status: "running", percent: null, method: "pacman", log: [] }],
    }
    for (const line of stale) b = applyJobEvent(b, { batch_id: "b", job_id: "blender", kind: "output", line })
    b = applyJobEvent(b, { batch_id: "b", job_id: "blender", kind: "finished", success: false })
    expect(b.jobs[0].mirrorFailure).toBe(true)
    expect(b.jobs[0].error).toMatch(/out of date or a mirror is broken/)
  })

  it("does not flag a flatpak failure, which a sync cannot help", () => {
    let b: Batch = {
      id: "b",
      action: "install",
      done: false,
      startedAt: 0,
      jobs: [{ id: "x", name: "X", action: "install", status: "running", percent: null, method: "flatpak", log: [] }],
    }
    b = applyJobEvent(b, { batch_id: "b", job_id: "x", kind: "output", line: "Failed to fetch something" })
    b = applyJobEvent(b, { batch_id: "b", job_id: "x", kind: "finished", success: false })
    expect(b.jobs[0].mirrorFailure).toBe(false)
  })
})
