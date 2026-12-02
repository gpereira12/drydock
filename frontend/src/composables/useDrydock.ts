import { ref, onMounted, onUnmounted } from "vue";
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
  ImageSummary,
  PruneOptions,
  PruneResult,
  RuntimeStatus,
  TerminalSession,
  VolumeSummary,
} from "../../bindings/drydock/internal/domain/models.js";

export type ActiveTab = "containers" | "storage" | "builds";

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

export function useDrydock() {
  const activeTab = ref<ActiveTab>("containers");
  const runtime = ref<RuntimeStatus | null>(null);
  const contexts = ref<DockerContextInfo[]>([]);
  const containers = ref<ContainerSummary[]>([]);
  const containerStats = ref<Record<string, ContainerStats>>({});
  const images = ref<ImageSummary[]>([]);
  const volumes = ref<VolumeSummary[]>([]);
  const customGroups = ref<ContainerGroup[]>([]);
  const builds = ref<BuildRecord[]>([]);
  const liveBuildLogs = ref<Record<string, string>>({});
  const diskUsage = ref<DiskUsage | null>(null);
  const loading = ref(false);
  const pendingAction = ref<PendingAction | null>(null);
  const errorMessage = ref<string | null>(null);
  const pruneFeedback = ref<PruneResult | null>(null);

  let timer: ReturnType<typeof setInterval> | null = null;
  const unsubs: (() => void)[] = [];

  async function refreshAll() {
    errorMessage.value = null;
    try {
      const [rt, groups, buildList, ctxList] = await Promise.all([
        DrydockService.GetRuntimeStatus(),
        DrydockService.ListCustomGroups(),
        DrydockService.ListBuilds(),
        DrydockService.ListContexts(),
      ]);
      runtime.value = rt;
      customGroups.value = groups ?? [];
      builds.value = buildList ?? [];
      contexts.value = ctxList ?? [];

      if (rt.running) {
        const [list, df, stats, imgs, vols] = await Promise.all([
          DrydockService.ListContainers(),
          DrydockService.GetDiskUsage(),
          DrydockService.GetContainersStats().catch(() => ({})),
          DrydockService.ListImages().catch(() => []),
          DrydockService.ListVolumes().catch(() => []),
        ]);
        containers.value = list ?? [];
        diskUsage.value = df;
        containerStats.value = (stats ?? {}) as Record<string, ContainerStats>;
        images.value = imgs ?? [];
        volumes.value = vols ?? [];
      } else {
        containers.value = [];
        containerStats.value = {};
        images.value = [];
        volumes.value = [];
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
      liveBuildLogs.value = { ...liveBuildLogs.value, [rec.id]: "" };
      const existingIdx = builds.value.findIndex((b) => b.id === rec.id);
      if (existingIdx >= 0) {
        builds.value[existingIdx] = rec;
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

  onMounted(() => {
    void initLoad();
    unsubs.push(
      Events.On("build:log", (event: { data: BuildLogEvent }) => {
        const payload = event.data;
        if (!payload?.buildId) return;
        const prev = liveBuildLogs.value[payload.buildId] ?? "";
        liveBuildLogs.value = {
          ...liveBuildLogs.value,
          [payload.buildId]: prev + payload.line + "\n",
        };
      }),
      Events.On("build:status", (event: { data: BuildRecord }) => {
        const rec = event.data;
        if (!rec?.id) return;
        const idx = builds.value.findIndex((b) => b.id === rec.id);
        if (idx >= 0) {
          builds.value[idx] = rec;
        } else {
          builds.value = [rec, ...builds.value];
        }
        if (rec.status === "success") {
          void refreshAll();
        }
      })
    );
    timer = setInterval(() => {
      void refreshAll();
    }, 5000);
  });

  onUnmounted(() => {
    if (timer) clearInterval(timer);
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
    pendingAction,
    errorMessage,
    pruneFeedback,
    refreshAll,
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
    toggleColima,
  };
}
