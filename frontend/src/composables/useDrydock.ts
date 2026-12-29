import { computed, ref, shallowRef, watch, onMounted, onUnmounted } from "vue";
import { Events } from "@wailsio/runtime";
import * as DrydockService from "../../bindings/drydock/internal/services/drydockservice.js";
import type {
  BuildLogEvent,
  BuildRecord,
  BuildRequest,
  ContainerGroup,
  ContainerInspect,
  ContainerStats,
  ContainerSummary,
  CreateContainerRequest,
  DiskUsage,
  DockerContextInfo,
  DockwatchSnapshot,
  ExtensionInfo,
  ImageSummary,
  PruneOptions,
  PruneResult,
  RuntimeStatus,
  TerminalSession,
  UpdateInfo,
  VolumeSummary,
} from "../../bindings/drydock/internal/domain/models.js";

export type ActiveTab = "containers" | "storage" | "builds" | "dockwatch";

export type ContainerActionType = "start" | "stop" | "restart" | "remove";

export type BatchActionType = "start" | "stop" | "restart";

export interface PendingAction {
  target: string;
  action: string;
}

const actionVerbMap: Record<ContainerActionType, string> = {
  start: "Starting...",
  stop: "Stopping...",
  restart: "Restarting...",
  remove: "Removing...",
};

const MAX_BUILD_LOG_LINES = 2000;

function computeContainersFingerprint(list: ContainerSummary[]): string {
  return list
    .map(
      (c) =>
        `${c.id}|${c.name}|${c.state}|${c.status}|${c.health}|${c.image}|${(c.ports ?? []).join(",")}|${(c.networks ?? []).join(",")}`
    )
    .join("\n");
}

export function useDrydock() {
  const activeTab = ref<ActiveTab>("containers");
  const runtime = ref<RuntimeStatus | null>(null);
  const contexts = ref<DockerContextInfo[]>([]);
  const containers = shallowRef<ContainerSummary[]>([]);
  const containerStats = shallowRef<Record<string, ContainerStats>>({});
  const images = shallowRef<ImageSummary[]>([]);
  const volumes = shallowRef<VolumeSummary[]>([]);
  const customGroups = ref<ContainerGroup[]>([]);
  const builds = shallowRef<BuildRecord[]>([]);
  const liveBuildLogs = shallowRef<Record<string, string>>({});
  const diskUsage = ref<DiskUsage | null>(null);
  const loading = ref(false);
  const refreshing = ref(false);
  const hasExternalChanges = ref(false);
  const pendingAction = ref<PendingAction | null>(null);
  const errorMessage = ref<string | null>(null);
  const pruneFeedback = ref<PruneResult | null>(null);
  const updateInfo = ref<UpdateInfo | null>(null);
  const extensions = ref<ExtensionInfo[]>([]);
  const dockwatchSnapshot = shallowRef<DockwatchSnapshot | null>(null);
  const dockwatchLoading = ref(false);

  const dockwatchEnabled = computed(() =>
    extensions.value.some((e) => e.id === "dockwatch" && e.enabled)
  );
  const worktreesEnabled = computed(() =>
    extensions.value.some((e) => e.id === "worktrees" && e.enabled)
  );
  const anyDockwatchTabEnabled = computed(
    () => dockwatchEnabled.value || worktreesEnabled.value
  );

  let timer: ReturnType<typeof setInterval> | null = null;
  let lastContainersFingerprint = "";
  let logFlushRafId: number | null = null;
  const pendingLogBuffers = new Map<string, string[]>();
  const unsubs: (() => void)[] = [];

  function flushPendingBuildLogs() {
    logFlushRafId = null;
    if (pendingLogBuffers.size === 0) return;

    const nextLogs = { ...liveBuildLogs.value };
    for (const [buildId, lines] of pendingLogBuffers.entries()) {
      const existing = nextLogs[buildId] ? nextLogs[buildId].split("\n") : [];
      if (existing.length > 0 && existing[existing.length - 1] === "") {
        existing.pop();
      }
      const merged = existing.concat(lines);
      const bounded =
        merged.length > MAX_BUILD_LOG_LINES
          ? merged.slice(merged.length - MAX_BUILD_LOG_LINES)
          : merged;
      nextLogs[buildId] = bounded.join("\n") + "\n";
    }
    pendingLogBuffers.clear();
    liveBuildLogs.value = nextLogs;
  }

  function scheduleBuildLogFlush() {
    if (logFlushRafId !== null) return;
    if (typeof requestAnimationFrame === "function") {
      logFlushRafId = requestAnimationFrame(flushPendingBuildLogs);
    } else {
      flushPendingBuildLogs();
    }
  }

  async function refreshAll() {
    if (typeof window !== "undefined" && window.location.search.includes("demo=1")) {
      runtime.value = {
        name: "Colima",
        running: true,
        socketPath: "unix:///Users/dev/.colima/default/docker.sock",
        dockerVersion: "29.5.2",
        message: "Colima is running",
      };
      contexts.value = [
        { name: "colima", host: "unix:///Users/dev/.colima/default/docker.sock", active: true },
        { name: "default", host: "unix:///var/run/docker.sock", active: false },
      ];
      containers.value = [
        { id: "c1", shortId: "8f3a1c2d9e4b", name: "acme-api-gateway-1", image: "nginx:1.27-alpine", state: "running", status: "Up 4 hours (healthy)", health: "healthy", composeProject: "acme-platform", composeService: "gateway", composeWorkingDir: "", composeConfigFile: "", ports: ["8080:80/tcp"], networks: ["acme_default"], createdAt: 1700000000 },
        { id: "c2", shortId: "4b9e2a1f7c8d", name: "acme-backend-api-1", image: "acme/backend-api:latest", state: "running", status: "Up 4 hours (healthy)", health: "healthy", composeProject: "acme-platform", composeService: "api", composeWorkingDir: "", composeConfigFile: "", ports: ["3000:3000/tcp"], networks: ["acme_default", "local_infra"], createdAt: 1700000000 },
        { id: "c3", shortId: "7d1c5e9a3b2f", name: "acme-worker-queue-1", image: "acme/worker:latest", state: "running", status: "Up 2 hours", health: "", composeProject: "acme-platform", composeService: "worker", composeWorkingDir: "", composeConfigFile: "", ports: [], networks: ["acme_default"], createdAt: 1700000000 },
        { id: "c4", shortId: "2a6f8c4e1d9b", name: "postgres-16-local", image: "postgres:16-alpine", state: "running", status: "Up 3 days (healthy)", health: "healthy", composeProject: "local-infra", composeService: "postgres", composeWorkingDir: "", composeConfigFile: "", ports: ["5432:5432/tcp"], networks: ["local_infra"], createdAt: 1700000000 },
        { id: "c5", shortId: "9c4e7b2a5f1d", name: "redis-7-cache", image: "redis:7-alpine", state: "running", status: "Up 3 days", health: "", composeProject: "local-infra", composeService: "redis", composeWorkingDir: "", composeConfigFile: "", ports: ["6379:6379/tcp"], networks: ["local_infra"], createdAt: 1700000000 },
        { id: "c6", shortId: "5e2b9d4c8a1f", name: "mailpit-dev", image: "axllent/mailpit:latest", state: "exited", status: "Exited (0) 2 hours ago", health: "", composeProject: "local-infra", composeService: "mailpit", composeWorkingDir: "", composeConfigFile: "", ports: ["8025:8025/tcp"], networks: ["local_infra"], createdAt: 1700000000 },
      ];
      containerStats.value = {
        c1: { cpuPercent: 0.4, memoryUsage: 24 * 1024 * 1024, memoryLimit: 4 * 1024 * 1024 * 1024 },
        c2: { cpuPercent: 3.2, memoryUsage: 186 * 1024 * 1024, memoryLimit: 4 * 1024 * 1024 * 1024 },
        c3: { cpuPercent: 1.8, memoryUsage: 142 * 1024 * 1024, memoryLimit: 4 * 1024 * 1024 * 1024 },
        c4: { cpuPercent: 0.9, memoryUsage: 248 * 1024 * 1024, memoryLimit: 4 * 1024 * 1024 * 1024 },
        c5: { cpuPercent: 0.2, memoryUsage: 38 * 1024 * 1024, memoryLimit: 4 * 1024 * 1024 * 1024 },
      };
      diskUsage.value = {
        imagesSize: 3.4 * 1024 * 1024 * 1024,
        imagesCount: 14,
        containersSize: 412 * 1024 * 1024,
        containersCount: 6,
        volumesSize: 1.2 * 1024 * 1024 * 1024,
        volumesCount: 5,
        buildCacheSize: 2.1 * 1024 * 1024 * 1024,
        totalSize: 7.1 * 1024 * 1024 * 1024,
      };
      images.value = [
        { id: "sha256:1", shortId: "8f3a1c2d9e4b", repoTags: ["nginx:1.27-alpine"], size: 44 * 1024 * 1024, created: 1700000000 },
        { id: "sha256:2", shortId: "2a6f8c4e1d9b", repoTags: ["postgres:16-alpine"], size: 248 * 1024 * 1024, created: 1700000000 },
      ];
      volumes.value = [
        { name: "local-infra_pgdata", driver: "local", mountpoint: "/var/lib/docker/volumes/local-infra_pgdata/_data", createdAt: "2026-11-28" },
      ];
      extensions.value = [
        { id: "dockwatch", name: "Dockwatch", description: "Monitor local dev servers, TCP ports, and mobile emulators.", enabled: true },
        { id: "worktrees", name: "Git Worktrees", description: "Inspect and prune Git worktrees across your Universes.", enabled: true },
      ];
      dockwatchSnapshot.value = {
        processes: [
          { pid: 48210, name: "vite", port: 5173, command: "vite --port 5173", workingDir: "/Users/dev/projects/acme-web", memoryMb: 142, universe: "acme-platform" },
          { pid: 48304, name: "node", port: 3000, command: "node dist/server.js", workingDir: "/Users/dev/projects/acme-api", memoryMb: 198, universe: "acme-platform" },
          { pid: 49112, name: "go", port: 8085, command: "go run ./cmd/worker", workingDir: "/Users/dev/projects/acme-worker", memoryMb: 46, universe: "acme-platform" },
          { pid: 50219, name: "python3", port: 8000, command: "uvicorn main:app --port 8000", workingDir: "/Users/dev/projects/ml-sandbox", memoryMb: 88, universe: "local-infra" },
        ],
        emulators: [
          { id: "emulator-5554", name: "Pixel 8 Pro (API 35)", platform: "android", status: "running" },
          { id: "sim-iphone-16-pro", name: "iPhone 16 Pro (iOS 18.2)", platform: "ios", status: "booted" },
        ],
        worktrees: [
          { path: "/Users/dev/projects/acme-api", repoRoot: "/Users/dev/projects/acme-api", branch: "main", commit: "a4f91c2", isMain: true, dirtyCount: 0, universe: "acme-platform" },
          { path: "/Users/dev/projects/acme-api-feat-oauth", repoRoot: "/Users/dev/projects/acme-api", branch: "feat/oauth2-pkce", commit: "9e2b7d1", isMain: false, dirtyCount: 3, universe: "acme-platform" },
          { path: "/Users/dev/projects/acme-web-fix-nav", repoRoot: "/Users/dev/projects/acme-web", branch: "fix/sidebar-collapse", commit: "c18d4e0", isMain: false, dirtyCount: 0, universe: "acme-platform" },
        ],
      };
      if (window.location.search.includes("tab=dockwatch")) {
        activeTab.value = "dockwatch";
      }
      return;
    }

    errorMessage.value = null;
    try {
      const [rt, groups, buildList, ctxList, extList] = await Promise.all([
        DrydockService.GetRuntimeStatus(),
        DrydockService.ListCustomGroups(),
        DrydockService.ListBuilds(),
        DrydockService.ListContexts(),
        DrydockService.ListExtensions().catch(() => []),
      ]);
      runtime.value = rt;
      customGroups.value = groups ?? [];
      builds.value = buildList ?? [];
      contexts.value = ctxList ?? [];
      extensions.value = extList ?? [];
      if (!anyDockwatchTabEnabled.value && activeTab.value === "dockwatch") {
        activeTab.value = "containers";
      } else if (activeTab.value === "dockwatch" && anyDockwatchTabEnabled.value) {
        void refreshDockwatch();
      }

      if (rt.running) {
        const [list, df, stats, imgs, vols] = await Promise.all([
          DrydockService.ListContainers(),
          DrydockService.GetDiskUsage(),
          DrydockService.GetContainersStats().catch(() => ({})),
          DrydockService.ListImages().catch(() => []),
          DrydockService.ListVolumes().catch(() => []),
        ]);
        const nextContainers = list ?? [];
        const nextFingerprint = computeContainersFingerprint(nextContainers);
        if (nextFingerprint !== lastContainersFingerprint) {
          lastContainersFingerprint = nextFingerprint;
          containers.value = nextContainers;
        }
        diskUsage.value = df;
        containerStats.value = (stats ?? {}) as Record<string, ContainerStats>;
        images.value = imgs ?? [];
        volumes.value = vols ?? [];
      } else {
        if (containers.value.length > 0) {
          containers.value = [];
        }
        lastContainersFingerprint = "";
        containerStats.value = {};
        images.value = [];
        volumes.value = [];
      }
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    }
  }

  async function refreshBackgroundTick() {
    if (typeof document !== "undefined" && document.visibilityState === "hidden") {
      return;
    }
    if (typeof window !== "undefined" && window.location.search.includes("demo=1")) {
      return;
    }

    try {
      if (activeTab.value === "dockwatch" && anyDockwatchTabEnabled.value) {
        await refreshDockwatch();
      }
      const rt = await DrydockService.GetRuntimeStatus();
      runtime.value = rt;
      if (!rt.running) {
        if (containers.value.length > 0) {
          containers.value = [];
        }
        lastContainersFingerprint = "";
        containerStats.value = {};
        images.value = [];
        volumes.value = [];
        return;
      }

      if (activeTab.value === "containers") {
        const [list, stats, groups] = await Promise.all([
          DrydockService.ListContainers(),
          DrydockService.GetContainersStats().catch(() => ({})),
          DrydockService.ListCustomGroups(),
        ]);
        const nextContainers = list ?? [];
        const nextFingerprint = computeContainersFingerprint(nextContainers);
        if (nextFingerprint !== lastContainersFingerprint) {
          lastContainersFingerprint = nextFingerprint;
          containers.value = nextContainers;
        }
        containerStats.value = (stats ?? {}) as Record<string, ContainerStats>;
        customGroups.value = groups ?? [];
      } else if (activeTab.value === "storage") {
        const [df, imgs, vols] = await Promise.all([
          DrydockService.GetDiskUsage(),
          DrydockService.ListImages().catch(() => []),
          DrydockService.ListVolumes().catch(() => []),
        ]);
        diskUsage.value = df;
        images.value = imgs ?? [];
        volumes.value = vols ?? [];
      } else if (activeTab.value === "builds") {
        const buildList = await DrydockService.ListBuilds();
        builds.value = buildList ?? [];
      }
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    }
  }

  async function initLoad() {
    loading.value = true;
    try {
      await refreshAll();
    } finally {
      loading.value = false;
    }
  }

  async function manualRefresh() {
    if (refreshing.value) return;
    refreshing.value = true;
    hasExternalChanges.value = false;
    const minSpin = new Promise((r) => setTimeout(r, 400));
    try {
      await Promise.all([refreshAll(), minSpin]);
    } finally {
      refreshing.value = false;
    }
  }

  async function createContainer(req: CreateContainerRequest): Promise<boolean> {
    pendingAction.value = { target: "container-create", action: "Creating..." };
    errorMessage.value = null;
    try {
      await DrydockService.CreateContainer(req);
      await refreshAll();
      return true;
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
      return false;
    } finally {
      pendingAction.value = null;
    }
  }

  async function runContainerAction(
    id: string,
    action: ContainerActionType
  ): Promise<boolean> {
    pendingAction.value = { target: id, action: actionVerbMap[action] };
    errorMessage.value = null;
    try {
      if (action === "start") await DrydockService.StartContainer(id);
      if (action === "stop") await DrydockService.StopContainer(id);
      if (action === "restart") await DrydockService.RestartContainer(id);
      if (action === "remove") await DrydockService.RemoveContainer(id);
      await refreshAll();
      return true;
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
      return false;
    } finally {
      pendingAction.value = null;
    }
  }

  async function runBatchAction(
    groupName: string,
    ids: string[],
    action: BatchActionType
  ): Promise<boolean> {
    pendingAction.value = {
      target: `group:${groupName}`,
      action: actionVerbMap[action],
    };
    errorMessage.value = null;
    try {
      await DrydockService.BatchContainerAction(ids, action);
      await refreshAll();
      return true;
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
      return false;
    } finally {
      pendingAction.value = null;
    }
  }

  async function saveGroup(group: ContainerGroup): Promise<boolean> {
    pendingAction.value = { target: "group-save", action: "Saving..." };
    errorMessage.value = null;
    try {
      const updated = await DrydockService.SaveCustomGroup(group);
      customGroups.value = updated ?? [];
      return true;
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
      return false;
    } finally {
      pendingAction.value = null;
    }
  }

  async function deleteGroup(id: string): Promise<boolean> {
    pendingAction.value = { target: `group-delete:${id}`, action: "Deleting..." };
    errorMessage.value = null;
    try {
      const updated = await DrydockService.DeleteCustomGroup(id);
      customGroups.value = updated ?? [];
      return true;
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
      return false;
    } finally {
      pendingAction.value = null;
    }
  }

  async function pickDirectory(): Promise<string> {
    try {
      return (await DrydockService.PickDirectory()) ?? "";
    } catch {
      return "";
    }
  }

  async function startBuild(req: BuildRequest): Promise<BuildRecord | null> {
    pendingAction.value = { target: "build-start", action: "Starting build..." };
    errorMessage.value = null;
    try {
      const rec = await DrydockService.StartBuild(req);
      pendingLogBuffers.delete(rec.id);
      liveBuildLogs.value = { ...liveBuildLogs.value, [rec.id]: "" };
      const existingIdx = builds.value.findIndex((b) => b.id === rec.id);
      if (existingIdx >= 0) {
        builds.value = builds.value.map((b, i) => (i === existingIdx ? rec : b));
      } else {
        builds.value = [rec, ...builds.value];
      }
      return rec;
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
      return null;
    } finally {
      pendingAction.value = null;
    }
  }

  async function cancelBuild(id: string): Promise<void> {
    try {
      await DrydockService.CancelBuild(id);
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    }
  }

  async function fetchLogs(id: string, tail = 200): Promise<string> {
    return DrydockService.GetContainerLogs(id, tail);
  }

  async function inspectContainer(id: string): Promise<ContainerInspect> {
    if (typeof window !== "undefined" && window.location.search.includes("demo=1")) {
      const c = containers.value.find((item) => item.id === id);
      return {
        id: c?.id ?? id,
        name: c?.name ?? "acme-backend-api-1",
        image: c?.image ?? "acme/backend-api:latest",
        created: "2026-12-03T10:15:00Z",
        restartCount: 0,
        env: [
          "NODE_ENV=production",
          "PORT=3000",
          "DATABASE_URL=postgres://acme:supersecret@postgres-16-local:5432/acme",
          "REDIS_URL=redis://redis-7-cache:6379",
          "JWT_SECRET=sk_live_98a7f6e5d4c3b2a1",
          "LOG_LEVEL=info",
        ],
        mounts: [
          { type: "bind", source: "/Users/dev/projects/acme-platform/api/src", destination: "/app/src", rw: true },
          { type: "bind", source: "/Users/dev/projects/acme-platform/config/nginx.conf", destination: "/etc/nginx/conf.d/default.conf", rw: false },
          { type: "volume", source: "/var/lib/docker/volumes/acme_uploads/_data", destination: "/app/uploads", rw: true },
        ],
        networks: [
          { name: "acme_default", ipAddress: "172.18.0.4", gateway: "172.18.0.1" },
          { name: "local_infra", ipAddress: "172.19.0.8", gateway: "172.19.0.1" },
        ],
      };
    }
    return DrydockService.InspectContainer(id);
  }

  async function getTerminalSession(id: string): Promise<TerminalSession> {
    return DrydockService.GetTerminalSession(id);
  }

  async function switchContext(host: string): Promise<void> {
    errorMessage.value = null;
    try {
      await DrydockService.SwitchContext(host);
      await refreshAll();
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    }
  }

  async function pruneAll(): Promise<boolean> {
    return pruneSelective({
      containers: true,
      images: true,
      volumes: true,
      buildCache: false,
    });
  }

  async function pruneSelective(opts: PruneOptions): Promise<boolean> {
    pendingAction.value = { target: "prune", action: "Pruning..." };
    errorMessage.value = null;
    pruneFeedback.value = null;
    try {
      pruneFeedback.value = await DrydockService.PruneSelective(opts);
      await refreshAll();
      return true;
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
      return false;
    } finally {
      pendingAction.value = null;
    }
  }

  async function removeImage(id: string): Promise<boolean> {
    pendingAction.value = { target: `image:${id}`, action: "Removing..." };
    errorMessage.value = null;
    try {
      await DrydockService.RemoveImage(id);
      await refreshAll();
      return true;
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
      return false;
    } finally {
      pendingAction.value = null;
    }
  }

  async function removeVolume(name: string): Promise<boolean> {
    pendingAction.value = { target: `volume:${name}`, action: "Removing..." };
    errorMessage.value = null;
    try {
      await DrydockService.RemoveVolume(name);
      await refreshAll();
      return true;
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
      return false;
    } finally {
      pendingAction.value = null;
    }
  }

  async function getMCPConfig(): Promise<string> {
    return DrydockService.GetMCPConfigJSON();
  }

  async function openReleasePage(): Promise<void> {
    const url = updateInfo.value?.releaseUrl;
    if (!url) return;
    await DrydockService.OpenURL(url);
  }

  async function toggleColima(start: boolean) {
    pendingAction.value = {
      target: "colima",
      action: start ? "Starting..." : "Stopping...",
    };
    errorMessage.value = null;
    try {
      if (start) {
        await DrydockService.StartColima();
      } else {
        await DrydockService.StopColima();
      }
      await refreshAll();
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    } finally {
      pendingAction.value = null;
    }
  }

  async function refreshDockwatch(): Promise<void> {
    if (typeof window !== "undefined" && window.location.search.includes("demo=1")) return;
    if (!anyDockwatchTabEnabled.value) return;
    dockwatchLoading.value = true;
    try {
      dockwatchSnapshot.value = await DrydockService.GetDockwatchSnapshot();
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    } finally {
      dockwatchLoading.value = false;
    }
  }

  async function toggleExtension(id: string, enabled: boolean): Promise<void> {
    pendingAction.value = { target: `ext:${id}`, action: enabled ? "Enabling..." : "Disabling..." };
    errorMessage.value = null;
    try {
      const updated = await DrydockService.SetExtensionEnabled(id, enabled);
      extensions.value = updated ?? [];
      if (!anyDockwatchTabEnabled.value && activeTab.value === "dockwatch") {
        activeTab.value = "containers";
        dockwatchSnapshot.value = null;
      } else if (activeTab.value === "dockwatch" && anyDockwatchTabEnabled.value) {
        await refreshDockwatch();
      }
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    } finally {
      pendingAction.value = null;
    }
  }

  async function killLocalProcess(pid: number): Promise<void> {
    pendingAction.value = { target: `pid:${pid}`, action: "Stopping..." };
    errorMessage.value = null;
    try {
      await DrydockService.KillLocalProcess(pid);
      await refreshDockwatch();
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    } finally {
      pendingAction.value = null;
    }
  }

  async function stopEmulator(platform: string, id: string): Promise<void> {
    pendingAction.value = { target: `emu:${id}`, action: "Stopping..." };
    errorMessage.value = null;
    try {
      await DrydockService.StopEmulator(platform, id);
      await refreshDockwatch();
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    } finally {
      pendingAction.value = null;
    }
  }

  async function removeWorktree(repoRoot: string, path: string): Promise<void> {
    pendingAction.value = { target: `wt:${path}`, action: "Removing..." };
    errorMessage.value = null;
    try {
      await DrydockService.RemoveWorktree(repoRoot, path);
      await refreshDockwatch();
    } catch (err) {
      errorMessage.value = err instanceof Error ? err.message : String(err);
    } finally {
      pendingAction.value = null;
    }
  }

  async function openLocalPort(port: number): Promise<void> {
    await DrydockService.OpenURL(`http://localhost:${port}`);
  }

  onMounted(() => {
    void initLoad();
    if (!(typeof window !== "undefined" && window.location.search.includes("demo=1"))) {
      void DrydockService.CheckForUpdates()
        .then((info) => {
          updateInfo.value = info;
        })
        .catch(() => {});
    }
    unsubs.push(
      Events.On("build:log", (event: { data: BuildLogEvent }) => {
        const payload = event.data;
        if (!payload?.buildId) return;
        const queue = pendingLogBuffers.get(payload.buildId);
        if (queue) {
          queue.push(payload.line);
        } else {
          pendingLogBuffers.set(payload.buildId, [payload.line]);
        }
        scheduleBuildLogFlush();
      }),
      Events.On("build:status", (event: { data: BuildRecord }) => {
        const rec = event.data;
        if (!rec?.id) return;
        const idx = builds.value.findIndex((b) => b.id === rec.id);
        if (idx >= 0) {
          builds.value = builds.value.map((b, i) => (i === idx ? rec : b));
        } else {
          builds.value = [rec, ...builds.value];
        }
        if (rec.status === "success") {
          void refreshAll();
        }
      }),
      Events.On("docker:changed", () => {
        if (!pendingAction.value && !refreshing.value) {
          hasExternalChanges.value = true;
        }
      })
    );

    if (typeof document !== "undefined") {
      const onVisibilityChange = () => {
        if (document.visibilityState === "visible") {
          void refreshBackgroundTick();
        }
      };
      document.addEventListener("visibilitychange", onVisibilityChange);
      unsubs.push(() => {
        document.removeEventListener("visibilitychange", onVisibilityChange);
      });
    }

    timer = setInterval(() => {
      void refreshBackgroundTick();
    }, 5000);
  });

  watch(activeTab, () => {
    void refreshBackgroundTick();
  });

  onUnmounted(() => {
    if (timer) clearInterval(timer);
    if (logFlushRafId !== null && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(logFlushRafId);
      logFlushRafId = null;
    }
    pendingLogBuffers.clear();
    unsubs.forEach((off) => off());
  });

  return {
    activeTab,
    runtime,
    contexts,
    containers,
    containerStats,
    images,
    volumes,
    customGroups,
    builds,
    liveBuildLogs,
    diskUsage,
    loading,
    refreshing,
    hasExternalChanges,
    pendingAction,
    errorMessage,
    pruneFeedback,
    updateInfo,
    extensions,
    dockwatchEnabled,
    worktreesEnabled,
    anyDockwatchTabEnabled,
    dockwatchSnapshot,
    dockwatchLoading,
    refreshAll,
    manualRefresh,
    createContainer,
    runContainerAction,
    runBatchAction,
    saveGroup,
    deleteGroup,
    pickDirectory,
    startBuild,
    cancelBuild,
    fetchLogs,
    inspectContainer,
    getTerminalSession,
    switchContext,
    pruneAll,
    pruneSelective,
    removeImage,
    removeVolume,
    getMCPConfig,
    openReleasePage,
    toggleColima,
    refreshDockwatch,
    toggleExtension,
    killLocalProcess,
    stopEmulator,
    removeWorktree,
    openLocalPort,
  };
}
