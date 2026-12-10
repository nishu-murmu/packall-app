import * as React from "react"
import { SOFTWARE, SOFTWARE_MAP } from "@/lib/software"
import { CATEGORIES } from "@/lib/categories"
import type {
  CategoryId,
  View,
  SystemPackage,
  PackageManagerInfo,
  ActionExecutionResult,
  BatchAction,
  DistroInfo,
  InstallMethod,
  InstallStep,
  MultiStepActionResult,
  DistroFilter,
  Batch,
  Job,
  AppUpdateInfo,
  JobEvent,
  PackageUpdate,
  RepoPackage,
} from "@/lib/types"
import { invoke } from "@tauri-apps/api/core"
import { listen } from "@tauri-apps/api/event"
import { applyJobEvent } from "@/lib/jobs-reducer"
import {
  buildCommands,
  buildSystemPackageCommands,
  buildPackageCommands,
  upgradeAllCommands,
  updateKey,
  UPGRADE_ORDER,
  bootstrapCommands,
  bootstrapAURCommands,
  missingUniversalFor,
  syntheticManager,
  matchesDistroFilter,
  optionInstalled,
  pickOption,
  type PickContext,
} from "@/lib/actions"
import { refreshMirrorsCommands, syncCommands, syncLabel } from "@/lib/mirrors"
import { toast } from "sonner"

interface AppState {
  view: View
  selectedCategoryId: CategoryId
  searchQuery: string
  selectedIndex: number
  installed: Set<string>
  selectedQueue: Set<string>
  sidebarOpen: boolean
  helpOpen: boolean
  searchFocused: boolean
  systemPackages: SystemPackage[]
  packageManagers: PackageManagerInfo[]
  distroInfo: DistroInfo | null
  inspectSoftwareId: string | null
  isLoadingSystem: boolean
  distroFilter: DistroFilter
  collapsedCategories: Set<string>
  batches: Batch[]
  jobsPanelOpen: boolean
  removeConfirmOpen: boolean
  passwordPromptOpen: boolean
  /** Prompt asking to install a missing Flatpak/Snap runtime or AUR helper. */
  toolPrompt: { tool: "flatpak" | "snap" | "aur"; count: number } | null
  busyIds: Set<string>
  /** Navigable ids in the list views — System, Repositories, Updates (set by the view). */
  systemNavIds: string[]
  /** Latest-release check for Packall itself; null until it answers. */
  appUpdate: AppUpdateInfo | null
  /** "idle" | "updating" | "updated" */
  appUpdateState: "idle" | "updating" | "updated"
  /** Installed packages with a newer version waiting. */
  updates: PackageUpdate[]
  /** The same, keyed by `manager/name` for badge lookups. */
  updatesByKey: Map<string, PackageUpdate>
  updatesChecking: boolean
  updatesChecked: boolean
  upgradeAllConfirmOpen: boolean

  setView: (view: View) => void
  setSelectedCategory: (id: CategoryId) => void
  setSearchQuery: (q: string) => void
  setSelectedIndex: (i: number) => void
  setInspectSoftwareId: (id: string | null) => void
  toggleInstalled: (id: string) => void
  toggleQueueItem: (id: string) => void
  clearQueue: () => void
  selectAllVisible: (ids: string[]) => void
  setSidebarOpen: (open: boolean) => void
  setHelpOpen: (open: boolean) => void
  setSearchFocused: (f: boolean) => void
  setDistroFilter: (f: DistroFilter) => void
  toggleCategoryCollapsed: (id: string) => void
  setJobsPanelOpen: (open: boolean) => void
  setRemoveConfirmOpen: (open: boolean) => void
  finishPasswordPrompt: (ok: boolean) => void
  finishToolPrompt: (ok: boolean) => void
  setSystemNavIds: (ids: string[]) => void
  /** Ask every manager what it could upgrade. */
  checkUpdates: () => Promise<void>
  setUpgradeAllConfirmOpen: (open: boolean) => void
  /** Run each manager's own full upgrade, one job per manager. */
  upgradeAll: () => Promise<void>
  /** Remember repository packages on screen, so queued ones can be resolved. */
  registerRepoPackages: (pkgs: RepoPackage[]) => void
  /** One-click entry point: starts at once, except removals which ask first. */
  requestBatch: (action: BatchAction) => Promise<void>
  /** Start `action` for every queued item (or `ids` when given) in the background. */
  runBatch: (action: BatchAction, ids?: string[], forceMethod?: InstallMethod | null) => Promise<void>
  cancelBatch: (batchId: string) => Promise<void>
  dismissBatch: (batchId: string) => void
  refreshSystemPackages: (opts?: { notify?: boolean }) => Promise<void>
  runPackageAction: (
    action: BatchAction,
    pkgNames: string[],
    manager?: string
  ) => Promise<ActionExecutionResult>
  runMultiStepAction: (steps: InstallStep[]) => Promise<MultiStepActionResult>
  goBack: () => void
  /** Ask GitHub again whether a newer Packall exists. */
  checkAppUpdate: (opts?: { notify?: boolean }) => Promise<void>
  /** Update Packall itself the way it was installed. */
  updatePackall: () => Promise<void>
  /** Retry a batch's failed downloads after syncing, optionally refreshing mirrors first. */
  retryBatch: (batchId: string, refreshMirrors: boolean) => Promise<void>
  /** Switch the host to fresh, working mirrors. */
  refreshMirrors: () => Promise<void>
  /** Whether Packall can switch mirrors on this host. */
  canRefreshMirrors: boolean
}

const AppStateContext = React.createContext<AppState | null>(null)

export function AppStateProvider({ children }: { children: React.ReactNode }) {
  const [view, setView] = React.useState<View>({ kind: "grid" })
  const [inspectSoftwareId, setInspectSoftwareId] = React.useState<string | null>(null)
  const [selectedCategoryId, setSelectedCategoryId] =
    React.useState<CategoryId>("browsers")
  const [searchQuery, setSearchQuery] = React.useState("")
  const [selectedIndex, setSelectedIndex] = React.useState(0)
  const [installed, setInstalled] = React.useState<Set<string>>(() => {
    try {
      const saved = localStorage.getItem("packall_installed") ?? localStorage.getItem("almanac_installed")
      return saved ? new Set(JSON.parse(saved)) : new Set()
    } catch {
      return new Set()
    }
  })
  const [selectedQueue, setSelectedQueue] = React.useState<Set<string>>(new Set())
  const [sidebarOpen, setSidebarOpen] = React.useState(true)
  const [helpOpen, setHelpOpen] = React.useState(false)
  const [searchFocused, setSearchFocused] = React.useState(false)
  const [distroFilter, setDistroFilterState] = React.useState<DistroFilter>(() => {
    try {
      return (localStorage.getItem("packall_distro_filter") as DistroFilter) || "all"
    } catch {
      return "all"
    }
  })
  const [collapsedCategories, setCollapsedCategories] = React.useState<Set<string>>(new Set())
  const [batches, setBatches] = React.useState<Batch[]>([])
  const [jobsPanelOpen, setJobsPanelOpen] = React.useState(false)
  const [removeConfirmOpen, setRemoveConfirmOpen] = React.useState(false)
  const [passwordPromptOpen, setPasswordPromptOpen] = React.useState(false)
  const [toolPrompt, setToolPrompt] = React.useState<{ tool: "flatpak" | "snap" | "aur"; count: number } | null>(null)
  const toolResolver = React.useRef<((ok: boolean) => void) | null>(null)
  const [systemNavIds, setSystemNavIds] = React.useState<string[]>([])
  const passwordResolver = React.useRef<((ok: boolean) => void) | null>(null)
  const startingIds = React.useRef<Set<string>>(new Set())
  const [systemPackages, setSystemPackages] = React.useState<SystemPackage[]>([])
  const [packageManagers, setPackageManagers] = React.useState<PackageManagerInfo[]>([])
  const [distroInfo, setDistroInfo] = React.useState<DistroInfo | null>(null)
  const [isLoadingSystem, setIsLoadingSystem] = React.useState(false)
  const [updates, setUpdates] = React.useState<PackageUpdate[]>([])
  const [updatesChecking, setUpdatesChecking] = React.useState(false)
  const [updatesChecked, setUpdatesChecked] = React.useState(false)
  const [upgradeAllConfirmOpen, setUpgradeAllConfirmOpen] = React.useState(false)
  const updatesInFlight = React.useRef(false)
  const repoPackages = React.useRef<Map<string, RepoPackage>>(new Map())
  const [, setViewStack] = React.useState<View[]>([{ kind: "grid" }])

  React.useEffect(() => {
    try {
      localStorage.setItem("packall_installed", JSON.stringify(Array.from(installed)))
    } catch {
      // ignore
    }
  }, [installed])

  // Refresh system packages and distro info from Tauri backend
  const refreshSystemPackages = React.useCallback(async (opts?: { notify?: boolean }) => {
    setIsLoadingSystem(true)
    const toastId = opts?.notify ? toast.loading("Scanning installed packages…") : undefined
    try {
      const [sysPkgs, managers, distro] = await Promise.all([
        invoke<SystemPackage[]>("get_system_packages").catch(() => []),
        invoke<PackageManagerInfo[]>("detect_package_managers").catch(() => []),
        invoke<DistroInfo>("get_distro_info").catch(() => ({
          id: "arch",
          name: "Arch Linux",
          pretty_name: "Arch Linux (Rolling)",
          preferred_manager: "paru",
          managers: [
            {
              id: "paru",
              name: "Paru (AUR)",
              available: true,
              is_aur: true,
              install_cmd: "paru -S --noconfirm",
              update_cmd: "paru -Syu --noconfirm",
              remove_cmd: "paru -Rns --noconfirm",
            },
            {
              id: "yay",
              name: "Yay (AUR)",
              available: true,
              is_aur: true,
              install_cmd: "yay -S --noconfirm",
              update_cmd: "yay -Syu --noconfirm",
              remove_cmd: "yay -Rns --noconfirm",
            },
            {
              id: "pacman",
              name: "Pacman",
              available: true,
              is_aur: false,
              install_cmd: "sudo pacman -S --noconfirm",
              update_cmd: "sudo pacman -Syu --noconfirm",
              remove_cmd: "sudo pacman -Rns --noconfirm",
            },
            {
              id: "flatpak",
              name: "Flatpak",
              available: true,
              is_aur: false,
              install_cmd: "flatpak install -y flathub",
              update_cmd: "flatpak update -y",
              remove_cmd: "flatpak uninstall -y",
            },
          ],
        })),
      ])

      setSystemPackages(sysPkgs)
      setPackageManagers(managers)
      setDistroInfo(distro)
      if (opts?.notify) {
        toast.success(`Scan complete — ${sysPkgs.length} package${sysPkgs.length === 1 ? "" : "s"} detected`, { id: toastId })
      }

      // Auto-mark packages as installed in Packall if detected on host system
      if (sysPkgs && sysPkgs.length > 0) {
        const sysNames = new Set(sysPkgs.map((p) => p.name.toLowerCase()))
        setInstalled((prev) => {
          const next = new Set(prev)
          for (const s of SOFTWARE) {
            if (
              sysNames.has(s.id.toLowerCase()) ||
              sysNames.has(s.name.toLowerCase()) ||
              s.install.some((o) => optionInstalled(o, sysPkgs))
            ) {
              next.add(s.id)
            }
          }
          return next
        })
      }
    } catch (err) {
      console.warn("Could not query system packages (running in web mode?):", err)
      if (opts?.notify) toast.error("Could not scan system packages", { id: toastId })
    } finally {
      setIsLoadingSystem(false)
    }
  }, [])

  const checkUpdates = React.useCallback(async () => {
    if (updatesInFlight.current) return
    updatesInFlight.current = true
    setUpdatesChecking(true)
    try {
      setUpdates(await invoke<PackageUpdate[]>("check_package_updates"))
      setUpdatesChecked(true)
    } catch (err) {
      console.warn("Could not check for updates (running in web mode?):", err)
    } finally {
      updatesInFlight.current = false
      setUpdatesChecking(false)
    }
  }, [])

  const updatesByKey = React.useMemo(
    () => new Map(updates.map((u) => [updateKey(u.manager, u.name), u])),
    [updates]
  )

  // Drop queued updates that no longer exist, e.g. after a batch upgraded them.
  React.useEffect(() => {
    setSelectedQueue((prev) => {
      const live = new Set(updates.map((u) => `update:${updateKey(u.manager, u.name)}`))
      const next = new Set([...prev].filter((id) => !id.startsWith("update:") || live.has(id)))
      return next.size === prev.size ? prev : next
    })
  }, [updates])

  const registerRepoPackages = React.useCallback((pkgs: RepoPackage[]) => {
    for (const p of pkgs) repoPackages.current.set(`repo:${p.manager}/${p.repo}/${p.name}`, p)
  }, [])

  // Initial load of system packages, then the (slower, networked) update check.
  React.useEffect(() => {
    refreshSystemPackages()
    void checkUpdates()
  }, [refreshSystemPackages, checkUpdates])

  const setViewWrapper = React.useCallback((v: View) => {
    setViewStack((prev) => [...prev, v])
    setView(v)
    setSelectedIndex(0)
  }, [])

  const goBack = React.useCallback(() => {
    if (inspectSoftwareId) {
      setInspectSoftwareId(null)
      return
    }
    setViewStack((prev) => {
      if (prev.length <= 1) {
        setView({ kind: "grid" })
        return [{ kind: "grid" }]
      }
      const newStack = prev.slice(0, -1)
      setView(newStack[newStack.length - 1])
      return newStack
    })
  }, [inspectSoftwareId])

  const toggleInstalled = React.useCallback((id: string) => {
    setInstalled((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }, [])

  const toggleQueueItem = React.useCallback((id: string) => {
    setSelectedQueue((prev) => {
      const next = new Set(prev)
      if (next.has(id)) {
        next.delete(id)
      } else {
        next.add(id)
      }
      return next
    })
  }, [])

  const clearQueue = React.useCallback(() => {
    setSelectedQueue(new Set())
  }, [])

  const selectAllVisible = React.useCallback((ids: string[]) => {
    setSelectedQueue((prev) => {
      const next = new Set(prev)
      const allSelected = ids.every((id) => next.has(id))
      if (allSelected) {
        // Deselect all visible
        ids.forEach((id) => next.delete(id))
      } else {
        // Select all visible
        ids.forEach((id) => next.add(id))
      }
      return next
    })
  }, [])

  const setDistroFilter = React.useCallback((f: DistroFilter) => {
    setDistroFilterState(f)
    setSelectedIndex(0)
    try {
      localStorage.setItem("packall_distro_filter", f)
    } catch {
      // ignore
    }
  }, [])

  const toggleCategoryCollapsed = React.useCallback((id: string) => {
    setCollapsedCategories((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
    setSelectedIndex(0)
  }, [])

  // ---- Background batch jobs -------------------------------------------------

  const batchesRef = React.useRef<Batch[]>([])
  React.useEffect(() => {
    batchesRef.current = batches
  }, [batches])

  const handleJobEvent = React.useCallback(
    (ev: JobEvent) => {
      const batch = batchesRef.current.find((b) => b.id === ev.batch_id)
      if (!batch) return
      const updated = applyJobEvent(batch, ev)
      batchesRef.current = batchesRef.current.map((b) => (b.id === batch.id ? updated : b))
      setBatches(batchesRef.current)

      if (ev.kind === "finished" && ev.success && SOFTWARE_MAP[ev.job_id]) {
        if (batch.action === "install") {
          setInstalled((prev) => new Set(prev).add(ev.job_id))
        } else if (batch.action === "remove") {
          setInstalled((prev) => {
            const next = new Set(prev)
            next.delete(ev.job_id)
            return next
          })
        }
      }

      // No completion toast: the progress card already shows the outcome and
      // dismisses itself. A second toast would be redundant.
      if (ev.kind === "batch_done") {
        void refreshSystemPackages()
        void checkUpdates()
      }
    },
    [refreshSystemPackages, checkUpdates]
  )

  React.useEffect(() => {
    let unlisten: (() => void) | undefined
    let cancelled = false
    try {
      Promise.resolve(listen<JobEvent>("packall-job", (e) => handleJobEvent(e.payload)))
        .then((fn) => {
          if (cancelled) fn?.()
          else unlisten = fn
        })
        .catch(() => {})
    } catch {
      // Not running inside Tauri.
    }
    return () => {
      cancelled = true
      unlisten?.()
    }
  }, [handleJobEvent])

  const busyIds = React.useMemo(() => {
    const ids = new Set<string>()
    for (const b of batches) {
      for (const j of b.jobs) {
        if (j.status === "queued" || j.status === "running") ids.add(j.id)
      }
    }
    return ids
  }, [batches])

  const askForPassword = React.useCallback(
    () =>
      new Promise<boolean>((resolve) => {
        passwordResolver.current = resolve
        setPasswordPromptOpen(true)
      }),
    []
  )

  const finishPasswordPrompt = React.useCallback((ok: boolean) => {
    passwordResolver.current?.(ok)
    passwordResolver.current = null
    setPasswordPromptOpen(false)
  }, [])

  const askInstallTool = React.useCallback(
    (tool: "flatpak" | "snap" | "aur", count: number) =>
      new Promise<boolean>((resolve) => {
        toolResolver.current = resolve
        setToolPrompt({ tool, count })
      }),
    []
  )

  const finishToolPrompt = React.useCallback((ok: boolean) => {
    toolResolver.current?.(ok)
    toolResolver.current = null
    setToolPrompt(null)
  }, [])

  // Gate on sudo, show the batch in the progress dock and start it in the
  // background. Shared by package actions and Packall's own update.
  const launchBatch = React.useCallback(
    async (
      action: BatchAction,
      jobs: Job[],
      specs: { id: string; name: string; commands: string[] }[],
      clearSelection = true,
      title?: string
    ) => {
      if (specs.length > 0 && specs.some((sp) => sp.commands.some((c) => /\bsudo\b/.test(c)))) {
        let state = "ready"
        try {
          state = await invoke<string>("sudo_state")
        } catch {
          state = "ready" // not running inside Tauri; the start call reports it
        }
        if (state === "unavailable") {
          toast.error("sudo is required to install system packages, but it was not found")
          return
        }
        if (state === "needs_password" && !(await askForPassword())) {
          return
        }
      }

      const batch: Batch = {
        id: `batch-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        action,
        title,
        // Keep each job's commands, so a failed one can be retried as it was.
        jobs: jobs.map((j) => {
          const spec = specs.find((sp) => sp.id === j.id)
          return spec ? { ...j, commands: spec.commands } : j
        }),
        done: specs.length === 0,
        startedAt: Date.now(),
      }
      batchesRef.current = [batch, ...batchesRef.current].slice(0, 5)
      setBatches(batchesRef.current)
      setJobsPanelOpen(true)
      if (clearSelection) setSelectedQueue(new Set())

      if (specs.length === 0) {
        toast.error("Nothing to do for the selected items")
        return
      }

      try {
        await invoke("start_batch", { batchId: batch.id, jobs: specs })
      } catch (err: unknown) {
        const message = err instanceof Error ? err.message : String(err)
        const failed: Batch = {
          ...batch,
          done: true,
          jobs: batch.jobs.map((j) =>
            j.status === "queued"
              ? { ...j, status: "failed", error: "Package actions need the Packall desktop app" }
              : j
          ),
        }
        batchesRef.current = batchesRef.current.map((b) => (b.id === batch.id ? failed : b))
        setBatches(batchesRef.current)
        toast.error(`Could not start background job: ${message}`)
      }
    },
    [askForPassword]
  )

  const startBatch = React.useCallback(
    async (action: BatchAction, targets: string[], forceMethod?: InstallMethod | null) => {

      const baseCtx: PickContext = { distro: distroInfo, managers: packageManagers, systemPackages, forceMethod }

      // If some apps can only come from a Flatpak/Snap runtime that is not
      // installed, offer to install that runtime first, then treat it as present.
      let effectiveManagers = packageManagers
      let bootstrapTool: "flatpak" | "snap" | "aur" | null = null
      if (action === "install") {
        const needed = new Map<"flatpak" | "snap" | "aur", number>()
        for (const id of targets) {
          const sw = SOFTWARE_MAP[id]
          if (!sw || installed.has(id)) continue
          const miss = missingUniversalFor(sw, baseCtx)
          if (miss) needed.set(miss, (needed.get(miss) ?? 0) + 1)
        }
        if (needed.size > 0) {
          const tool: "flatpak" | "snap" | "aur" =
            needed.has("flatpak") ? "flatpak" : needed.has("aur") ? "aur" : "snap"
          if (await askInstallTool(tool, needed.get(tool) ?? 0)) {
            bootstrapTool = tool
            const synthId = tool === "aur" ? "yay" : tool
            effectiveManagers = [...packageManagers, syntheticManager(synthId)]
          }
        }
      }

      const ctx: PickContext = { distro: distroInfo, managers: effectiveManagers, systemPackages, forceMethod }
      const jobs: Job[] = []
      const specs: { id: string; name: string; commands: string[] }[] = []

      for (const id of targets) {
        const sw = SOFTWARE_MAP[id]
        const base: Job = { id, name: sw?.name ?? id, action, status: "queued", percent: null, log: [] }

        // A package picked in the Repositories view.
        if (id.startsWith("repo:")) {
          const pkg = repoPackages.current.get(id)
          const named = { ...base, name: pkg?.name ?? id }
          if (!pkg) {
            jobs.push({ ...named, status: "skipped", error: "Search for it again in Repositories" })
          } else if (action !== "install") {
            jobs.push({ ...named, status: "skipped", error: `Install it first — ${action} works on installed packages` })
          } else {
            const commands = buildPackageCommands("install", pkg.manager, pkg.name, packageManagers)
            if (commands.length === 0) {
              jobs.push({ ...named, status: "skipped", error: "Cannot install this package automatically" })
            } else {
              jobs.push({ ...named, method: pkg.manager })
              specs.push({ id, name: pkg.name, commands })
            }
          }
          continue
        }

        // A package picked in the Updates view.
        if (id.startsWith("update:")) {
          const u = updatesByKey.get(id.slice("update:".length))
          const named = { ...base, name: u?.name ?? id.slice("update:".length) }
          if (!u) {
            jobs.push({ ...named, status: "skipped", error: "Already up to date" })
          } else if (action !== "update") {
            jobs.push({ ...named, status: "skipped", error: "Use Update for packages in the Updates view" })
          } else if (u.manager === "pacman") {
            // Arch does not support partial upgrades.
            jobs.push({ ...named, method: "pacman", status: "skipped", error: "Arch only supports full upgrades — use Update all" })
          } else {
            const commands = buildPackageCommands("update", u.manager, u.manager === "flatpak" && u.id ? u.id : u.name, packageManagers)
            if (commands.length === 0) {
              jobs.push({ ...named, status: "skipped", error: "Cannot update this package automatically" })
            } else {
              jobs.push({ ...named, method: u.manager })
              specs.push({ id, name: u.name, commands })
            }
          }
          continue
        }

        if (!sw) {
          // Not in the catalogue: a raw package picked from the System view.
          const sysPkg = systemPackages.find((p) => p.name === id)
          const commands =
            sysPkg && action !== "install"
              ? buildSystemPackageCommands(action, sysPkg, packageManagers)
              : []
          if (!sysPkg || commands.length === 0) {
            jobs.push({ ...base, status: "skipped", error: "Cannot manage this package automatically" })
          } else {
            jobs.push({ ...base, method: sysPkg.manager })
            specs.push({ id, name: id, commands })
          }
          continue
        }
        if (action === "install" && installed.has(id)) {
          jobs.push({ ...base, status: "skipped", error: "Already installed" })
          continue
        }
        if (action !== "install" && !installed.has(id)) {
          jobs.push({ ...base, status: "skipped", error: "Not installed" })
          continue
        }
        const opt = pickOption(sw, action, ctx)
        const commands = opt ? buildCommands(action, opt, effectiveManagers) : []
        if (!opt || commands.length === 0) {
          jobs.push({
            ...base,
            status: "skipped",
            error: "No automatic method for this system — open Details for manual steps",
          })
          continue
        }
        jobs.push({ ...base, method: opt.method })
        specs.push({ id, name: sw.name, commands })
      }

      // Prepend a one-off job that installs the chosen runtime, so it exists
      // before the apps that need it run.
      if (bootstrapTool && specs.length > 0) {
        const setupCommands = bootstrapTool === "aur"
          ? bootstrapAURCommands("yay", distroInfo)
          : bootstrapCommands(bootstrapTool, distroInfo, packageManagers)
        if (setupCommands.length > 0) {
          const setupId = `__setup_${bootstrapTool}__`
          const toolName = bootstrapTool === "flatpak" ? "Flatpak" : bootstrapTool === "aur" ? "yay (AUR helper)" : "Snap"
          jobs.unshift({
            id: setupId,
            name: `Install ${toolName}`,
            action,
            status: "queued",
            percent: null,
            method: "manual",
            log: [],
          })
          specs.unshift({ id: setupId, name: `Install ${toolName}`, commands: setupCommands })
        }
      }

      await launchBatch(action, jobs, specs)
    },
    [distroInfo, packageManagers, systemPackages, installed, updatesByKey, askInstallTool, launchBatch]
  )

  // ── Updating Packall itself ───────────────────────────────────────────
  const [appUpdate, setAppUpdate] = React.useState<AppUpdateInfo | null>(null)
  const [appUpdateState, setAppUpdateState] = React.useState<"idle" | "updating" | "updated">("idle")
  const updatePackallRef = React.useRef<() => Promise<void>>(async () => {})

  const checkAppUpdate = React.useCallback(async (opts?: { notify?: boolean }) => {
    let info: AppUpdateInfo
    try {
      info = await invoke<AppUpdateInfo>("check_app_update")
    } catch (err) {
      // Offline or rate limited: only say so when the user asked.
      if (opts?.notify) toast.error(`Could not check for updates: ${err instanceof Error ? err.message : String(err)}`)
      return
    }
    setAppUpdate(info)
    if (info.available) {
      toast.info(`Packall ${info.latest} is available`, {
        description: `You have ${info.current}.`,
        duration: 15000,
        action: { label: "Update", onClick: () => void updatePackallRef.current() },
      })
    } else if (opts?.notify) {
      toast.success(`Packall ${info.current} is the latest version`)
    }
  }, [])

  React.useEffect(() => {
    void checkAppUpdate()
  }, [checkAppUpdate])

  const updatePackall = React.useCallback(async () => {
    const info = appUpdate
    if (!info?.available || appUpdateState !== "idle") return
    if (info.method === "appimage") {
      setAppUpdateState("updating")
      const id = toast.loading(`Downloading Packall ${info.latest}…`)
      try {
        const v = await invoke<string>("apply_app_update")
        setAppUpdateState("updated")
        toast.success(`Updated to Packall ${v}`, { id, description: "Restart Packall to use the new version." })
      } catch (err) {
        setAppUpdateState("idle")
        toast.error(`Update failed: ${err instanceof Error ? err.message : String(err)}`, { id })
      }
      return
    }
    if ((info.method === "deb" || info.method === "rpm") && info.commands.length > 0) {
      const jobId = "__packall_self_update__"
      await launchBatch(
        "update",
        [{ id: jobId, name: `Packall ${info.latest}`, action: "update", status: "queued", percent: null, method: info.method, log: [] }],
        [{ id: jobId, name: `Packall ${info.latest}`, commands: info.commands }],
        false
      )
      return
    }
    // Built from source or installed some other way: send them to the release.
    try {
      await invoke("open_external_url", { url: info.releaseUrl })
    } catch {
      window.open(info.releaseUrl, "_blank", "noopener")
    }
  }, [appUpdate, appUpdateState, launchBatch])

  React.useEffect(() => {
    updatePackallRef.current = updatePackall
  }, [updatePackall])


  const upgradeAll = React.useCallback(async () => {
    setUpgradeAllConfirmOpen(false)
    const counts = new Map<string, number>()
    for (const u of updates) counts.set(u.manager, (counts.get(u.manager) ?? 0) + 1)
    if (counts.size === 0) {
      toast.info("Everything is up to date")
      return
    }
    const order = [...UPGRADE_ORDER, ...[...counts.keys()].filter((m) => !UPGRADE_ORDER.includes(m))]
    const jobs: Job[] = []
    const specs: { id: string; name: string; commands: string[] }[] = []
    for (const mgr of order) {
      const n = counts.get(mgr)
      if (!n) continue
      const id = `__upgrade_${mgr}__`
      const name = `Upgrade ${mgr} — ${n} package${n === 1 ? "" : "s"}`
      const commands = upgradeAllCommands(mgr, packageManagers)
      if (commands.length === 0) {
        jobs.push({ id, name, action: "update", status: "skipped", percent: null, log: [], error: "Cannot upgrade these from here" })
        continue
      }
      jobs.push({ id, name, action: "update", status: "queued", percent: null, method: mgr, log: [] })
      specs.push({ id, name, commands })
    }
    await launchBatch("update", jobs, specs)
  }, [updates, packageManagers, launchBatch])

  const runBatch = React.useCallback(
    async (action: BatchAction, ids?: string[], forceMethod?: InstallMethod | null) => {
      const requested = ids ?? Array.from(selectedQueue)
      // Ignore anything that is already running or being started: repeated
      // clicks must not start the same job twice.
      const busyNow = new Set<string>()
      for (const b of batchesRef.current) {
        for (const j of b.jobs) if (j.status === "queued" || j.status === "running") busyNow.add(j.id)
      }
      const targets = requested.filter((id) => !busyNow.has(id) && !startingIds.current.has(id))
      if (targets.length === 0) {
        if (requested.length > 0) toast.info("Already in progress")
        return
      }
      targets.forEach((id) => startingIds.current.add(id))
      try {
        await startBatch(action, targets, forceMethod)
      } finally {
        targets.forEach((id) => startingIds.current.delete(id))
      }
    },
    [selectedQueue, startBatch]
  )

  const requestBatch = React.useCallback(
    async (action: BatchAction) => {
      if (selectedQueue.size === 0) return
      if (action === "remove") {
        setRemoveConfirmOpen(true)
        return
      }
      await runBatch(action)
    },
    [selectedQueue, runBatch]
  )

  const cancelBatch = React.useCallback(async (batchId: string) => {
    try {
      await invoke("cancel_batch_job", { batchId })
    } catch {
      // ignore
    }
  }, [])

  const dismissBatch = React.useCallback((batchId: string) => {
    batchesRef.current = batchesRef.current.filter((b) => b.id !== batchId)
    setBatches(batchesRef.current)
  }, [])

  const canRefreshMirrors = refreshMirrorsCommands(distroInfo).length > 0

  const retryBatch = React.useCallback(
    async (batchId: string, refreshMirrors: boolean) => {
      const prev = batchesRef.current.find((b) => b.id === batchId)
      if (!prev) return
      const failed = prev.jobs.filter((j) => j.status === "failed" && j.mirrorFailure && j.commands?.length)
      if (failed.length === 0) return

      const jobs: Job[] = []
      const specs: { id: string; name: string; commands: string[] }[] = []
      const add = (id: string, name: string, commands: string[], method?: string) => {
        jobs.push({ id, name, action: prev.action, status: "queued", percent: null, method, log: [] })
        specs.push({ id, name, commands })
      }

      if (refreshMirrors) {
        const cmds = refreshMirrorsCommands(distroInfo)
        if (cmds.length > 0) add("__mirrors__", "Refresh mirrors", cmds)
      }
      // One sync per distinct command set: pacman and yay jobs share one.
      const synced = new Set<string>()
      for (const j of failed) {
        const cmds = syncCommands(j.method)
        const key = cmds.join("\n")
        if (synced.has(key)) continue
        synced.add(key)
        add(`__sync_${j.method}__`, `Sync ${syncLabel(j.method)} package databases`, cmds, j.method)
      }
      // A failed sync from an earlier retry is redone by the sync above.
      for (const j of failed) {
        if (j.id.startsWith("__sync_")) continue
        add(j.id, j.name, j.commands ?? [], j.method)
      }

      dismissBatch(batchId)
      await launchBatch(prev.action, jobs, specs, false, `Retry ${prev.action}`)
    },
    [distroInfo, dismissBatch, launchBatch]
  )

  const refreshMirrors = React.useCallback(async () => {
    const cmds = refreshMirrorsCommands(distroInfo)
    if (cmds.length === 0) {
      toast.info("Packall cannot switch mirrors on this system automatically")
      return
    }
    const id = "__mirrors__"
    await launchBatch(
      "update",
      [{ id, name: "Refresh mirrors", action: "update", status: "queued", percent: null, log: [] }],
      [{ id, name: "Refresh mirrors", commands: cmds }],
      false,
      "Refresh mirrors"
    )
  }, [distroInfo, launchBatch])

  const runPackageAction = React.useCallback(
    async (
      action: BatchAction,
      pkgNames: string[],
      manager?: string
    ): Promise<ActionExecutionResult> => {
      try {
        const result = await invoke<ActionExecutionResult>("execute_package_action", {
          action,
          packages: pkgNames,
          manager: manager || null,
        })

        if (result.success) {
          toast.success(`Action '${action}' completed successfully!`)
          // Update installed status in UI
          if (action === "install") {
            setInstalled((prev) => {
              const next = new Set(prev)
              pkgNames.forEach((name) => next.add(name))
              return next
            })
          } else if (action === "remove") {
            setInstalled((prev) => {
              const next = new Set(prev)
              pkgNames.forEach((name) => next.delete(name))
              return next
            })
          }
          // Refresh background system status
          refreshSystemPackages()
        } else {
          toast.error(`Action '${action}' failed: ${result.error || "Unknown error"}`)
        }
        return result
      } catch (err: unknown) {
        const message = err instanceof Error ? err.message : String(err)
        toast.error(`Execution error: ${message}`)
        return {
          success: false,
          command: `${action} ${pkgNames.join(" ")}`,
          output: "",
          error: message,
        }
      }
    },
    [refreshSystemPackages]
  )

  const runMultiStepAction = React.useCallback(
    async (steps: InstallStep[]): Promise<MultiStepActionResult> => {
      try {
        const result = await invoke<MultiStepActionResult>("execute_multi_step_action", {
          steps: steps.map((s) => ({
            title: s.title,
            command: s.command,
            description: s.description || null,
          })),
        })

        if (result.success) {
          toast.success(
            `Multi-step installation completed successfully (${result.completed_steps}/${result.total_steps} steps)`
          )
          refreshSystemPackages()
        } else {
          toast.error(
            `Multi-step execution halted at step ${result.completed_steps + 1}: ${result.error || "Command error"}`
          )
        }
        return result
      } catch (err: unknown) {
        const message = err instanceof Error ? err.message : String(err)
        toast.error(`Execution error: ${message}`)
        return {
          success: false,
          completed_steps: 0,
          total_steps: steps.length,
          step_results: [],
          error: message,
        }
      }
    },
    [refreshSystemPackages]
  )

  const setSelectedCategory = React.useCallback(
    (id: CategoryId) => {
      setSelectedCategoryId(id)
      setViewWrapper({ kind: "grid" })
    },
    [setViewWrapper]
  )

  const value: AppState = {
    view,
    selectedCategoryId,
    searchQuery,
    selectedIndex,
    installed,
    selectedQueue,
    sidebarOpen,
    helpOpen,
    searchFocused,
    systemPackages,
    packageManagers,
    distroInfo,
    inspectSoftwareId,
    isLoadingSystem,
    distroFilter,
    collapsedCategories,
    batches,
    jobsPanelOpen,
    removeConfirmOpen,
    passwordPromptOpen,
    toolPrompt,
    busyIds,
    systemNavIds,
    appUpdate,
    appUpdateState,
    updates,
    updatesByKey,
    updatesChecking,
    updatesChecked,
    upgradeAllConfirmOpen,
    setView: setViewWrapper,
    setSelectedCategory,
    setSearchQuery,
    setSelectedIndex,
    setInspectSoftwareId,
    toggleInstalled,
    toggleQueueItem,
    clearQueue,
    selectAllVisible,
    setSidebarOpen,
    setHelpOpen,
    setSearchFocused,
    setDistroFilter,
    toggleCategoryCollapsed,
    setJobsPanelOpen,
    setRemoveConfirmOpen,
    finishPasswordPrompt,
    finishToolPrompt,
    setSystemNavIds,
    checkUpdates,
    setUpgradeAllConfirmOpen,
    upgradeAll,
    registerRepoPackages,
    requestBatch,
    runBatch,
    cancelBatch,
    dismissBatch,
    refreshSystemPackages,
    runPackageAction,
    runMultiStepAction,
    goBack,
    checkAppUpdate,
    updatePackall,
    retryBatch,
    refreshMirrors,
    canRefreshMirrors,
  }

  return (
    <AppStateContext.Provider value={value}>{children}</AppStateContext.Provider>
  )
}

export function useAppState() {
  const ctx = React.useContext(AppStateContext)
  if (!ctx) throw new Error("useAppState must be used within AppStateProvider")
  return ctx
}

/**
 * Filtered software hook.
 * CRITICAL FEATURE: Global search searches across ALL categories regardless
 * of which category is currently selected!
 */
export function useFilteredSoftware() {
  const { view, searchQuery, installed, distroFilter } = useAppState()

  return React.useMemo(() => {
    let list = SOFTWARE

    if (view.kind === "installed") {
      list = list.filter((s) => installed.has(s.id))
    }

    if (distroFilter !== "all") {
      list = list.filter((s) => matchesDistroFilter(s, distroFilter))
    }

    // Global search covers every category regardless of the selected one.
    const q = searchQuery.trim().toLowerCase()
    if (q) {
      list = list.filter(
        (s) =>
          s.name.toLowerCase().includes(q) ||
          s.tagline.toLowerCase().includes(q) ||
          s.description.toLowerCase().includes(q) ||
          s.category.toLowerCase().includes(q) ||
          s.tags.some((t) => t.toLowerCase().includes(q))
      )
    }

    // Order by category (matching the on-screen sections) so the keyboard
    // cursor index lines up with what is drawn.
    const order = new Map(CATEGORIES.map((c, i) => [c.id, i]))
    return [...list].sort((a, b) => (order.get(a.category) ?? 99) - (order.get(b.category) ?? 99))
  }, [view, searchQuery, installed, distroFilter])
}

/** The filtered list minus collapsed categories: exactly what is on screen. */
export function useNavigableSoftware() {
  const filtered = useFilteredSoftware()
  const { collapsedCategories } = useAppState()
  return React.useMemo(
    () => filtered.filter((s) => !collapsedCategories.has(s.category)),
    [filtered, collapsedCategories]
  )
}

export function useCategoryCount(id: CategoryId) {
  return React.useMemo(
    () => SOFTWARE.filter((s) => s.category === id).length,
    [id]
  )
}

export { CATEGORIES }
