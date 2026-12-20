<script setup lang="ts">
import { computed, defineAsyncComponent, reactive, ref, watch } from "vue";
import {
  Play,
  Square,
  RotateCw,
  Trash2,
  Terminal,
  Search,
  Layers,
  X,
  ChevronDown,
  Loader2,
  FolderPlus,
  Pencil,
  Plus,
  Info,
  Hammer,
  MoreHorizontal,
  ChevronsUpDown,
  SlidersHorizontal,
  List,
  Network,
} from "lucide-vue-next";

const ContainersMapView = defineAsyncComponent(
  () => import("./ContainersMapView.vue")
);
import ConfirmDialog from "./ConfirmDialog.vue";
import CreateContainerModal from "./CreateContainerModal.vue";
import GroupModal from "./GroupModal.vue";
import OnboardingCard from "./OnboardingCard.vue";
import { useI18n } from "../composables/useI18n";
import type { DrawerTab } from "./ContainerDrawer.vue";
import type {
  ContainerGroup,
  ContainerStats,
  ContainerSummary,
  CreateContainerRequest,
} from "../../bindings/drydock/internal/domain/models.js";
import type {
  BatchActionType,
  ContainerActionType,
  PendingAction,
} from "../composables/useDrydock";

type GroupMode = "stack" | "image" | "custom";

const props = defineProps<{
  containers: ContainerSummary[];
  containerStats: Record<string, ContainerStats>;
  customGroups: ContainerGroup[];
  pendingAction: PendingAction | null;
  runtimeRunning: boolean;
  fetchLogs: (id: string, tail?: number) => Promise<string>;
  runAction: (id: string, action: ContainerActionType) => Promise<boolean>;
  runBatchAction: (
    groupName: string,
    ids: string[],
    action: BatchActionType
  ) => Promise<boolean>;
  saveGroup: (group: ContainerGroup) => Promise<boolean>;
  deleteGroup: (id: string) => Promise<boolean>;
  createContainer: (req: CreateContainerRequest) => Promise<boolean>;
}>();

const emit = defineEmits<{
  (e: "open-drawer", container: ContainerSummary, tab: DrawerTab): void;
  (e: "rebuild", container: ContainerSummary): void;
}>();

const { t } = useI18n();
const search = ref("");
const viewMode = ref<"list" | "map">("list");
const stateFilter = ref<"all" | "running" | "stopped">("all");
const groupMode = ref<GroupMode>("stack");
const collapsedGroups = reactive<Record<string, boolean>>({});

const DEFAULT_GROUP_RENDER_CAP = 60;
const groupRenderLimits = reactive<Record<string, number>>({});

watch([search, stateFilter, groupMode], () => {
  for (const key of Object.keys(groupRenderLimits)) {
    delete groupRenderLimits[key];
  }
});

function visibleGroupItems(group: { name: string; items: ContainerSummary[] }): ContainerSummary[] {
  const limit = groupRenderLimits[group.name] ?? DEFAULT_GROUP_RENDER_CAP;
  return group.items.length > limit ? group.items.slice(0, limit) : group.items;
}

function hiddenGroupCount(group: { name: string; items: ContainerSummary[] }): number {
  const limit = groupRenderLimits[group.name] ?? DEFAULT_GROUP_RENDER_CAP;
  return Math.max(0, group.items.length - limit);
}

function expandGroupLimit(groupName: string, total: number, step = 100) {
  const current = groupRenderLimits[groupName] ?? DEFAULT_GROUP_RENDER_CAP;
  groupRenderLimits[groupName] = Math.min(total, current + step);
}

function showAllInGroup(groupName: string, total: number) {
  groupRenderLimits[groupName] = total;
}

const groupModalOpen = ref(false);
const editingGroup = ref<ContainerGroup | null>(null);
const createModalOpen = ref(false);
const filterMenuOpen = ref(false);
const newMenuOpen = ref(false);
const openRowMenuId = ref<string | null>(null);

const allCollapsed = computed(
  () =>
    groupedStacks.value.length > 0 &&
    groupedStacks.value.every((g) => Boolean(collapsedGroups[g.name]))
);

function toggleCollapseAll() {
  const next = !allCollapsed.value;
  for (const g of groupedStacks.value) {
    collapsedGroups[g.name] = next;
  }
}

async function handleCreateContainer(req: CreateContainerRequest) {
  const ok = await props.createContainer(req);
  if (ok) {
    createModalOpen.value = false;
  }
}

interface ConfirmRequest {
  kind: "single" | "batch";
  title: string;
  description: string;
  confirmLabel: string;
  variant: "danger" | "warning" | "primary";
  targetKey: string;
  execute: () => Promise<boolean>;
}

const confirmRequest = ref<ConfirmRequest | null>(null);

const actionMeta: Record<
  ContainerActionType,
  {
    title: string;
    verb: string;
    variant: "danger" | "warning" | "primary";
    detail: string;
  }
> = {
  start: {
    title: "Start container",
    verb: "Start",
    variant: "primary",
    detail: "This will start the container and expose its configured ports.",
  },
  stop: {
    title: "Stop container",
    verb: "Stop",
    variant: "warning",
    detail: "This will gracefully stop the running container.",
  },
  restart: {
    title: "Restart container",
    verb: "Restart",
    variant: "warning",
    detail: "This will stop and start the container again.",
  },
  remove: {
    title: "Remove container",
    verb: "Remove",
    variant: "danger",
    detail:
      "This will permanently delete the container (and force-stop it if running). Unsaved container filesystem changes will be lost.",
  },
};

const isModalLoading = computed(() => {
  if (!confirmRequest.value || !props.pendingAction) return false;
  return props.pendingAction.target === confirmRequest.value.targetKey;
});

function requestSingleAction(
  container: ContainerSummary,
  action: ContainerActionType
) {
  const meta = actionMeta[action];
  confirmRequest.value = {
    kind: "single",
    title: meta.title,
    description: `${meta.verb} container '${container.name}' (${container.shortId})? ${meta.detail}`,
    confirmLabel: meta.verb,
    variant: meta.variant,
    targetKey: container.id,
    execute: () => props.runAction(container.id, action),
  };
}

function requestBatchAction(
  groupName: string,
  items: ContainerSummary[],
  action: BatchActionType
) {
  const meta = actionMeta[action];
  const ids = items.map((c) => c.id);
  confirmRequest.value = {
    kind: "batch",
    title: `${meta.verb} all in '${groupName}'`,
    description: `This will ${action} ${ids.length} container(s) in group '${groupName}'.`,
    confirmLabel: `${meta.verb} All (${ids.length})`,
    variant: meta.variant,
    targetKey: `group:${groupName}`,
    execute: () => props.runBatchAction(groupName, ids, action),
  };
}

function requestRebuild(container: ContainerSummary) {
  if (!container.composeWorkingDir || !container.composeService) {
    emit("rebuild", container);
    return;
  }
  confirmRequest.value = {
    kind: "single",
    title: `Rebuild '${container.composeService}'`,
    description: `Run 'docker compose up --build -d --no-deps ${container.composeService}' in ${container.composeWorkingDir}?`,
    confirmLabel: "Rebuild Service",
    variant: "primary",
    targetKey: "build-start",
    execute: async () => {
      emit("rebuild", container);
      return true;
    },
  };
}

async function confirmAction() {
  if (!confirmRequest.value) return;
  await confirmRequest.value.execute();
  confirmRequest.value = null;
}

function toggleGroup(name: string) {
  collapsedGroups[name] = !collapsedGroups[name];
}

function openCreateGroup() {
  editingGroup.value = null;
  groupModalOpen.value = true;
}

function openEditGroup(group: ContainerGroup) {
  editingGroup.value = group;
  groupModalOpen.value = true;
}

async function handleSaveGroup(group: ContainerGroup) {
  const ok = await props.saveGroup(group);
  if (ok) {
    groupModalOpen.value = false;
    groupMode.value = "custom";
  }
}

function formatImageLabel(image: string): string {
  if (image.startsWith("sha256:") && image.length > 19) {
    return `${image.slice(0, 19)}…`;
  }
  return image;
}

function formatMemMB(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 MB";
  const mb = bytes / (1024 * 1024);
  if (mb >= 1024) return `${(mb / 1024).toFixed(1)} GB`;
  return `${mb.toFixed(0)} MB`;
}

function extractImageGroup(image: string): string {
  if (!image || image.startsWith("sha256:")) return "Untagged / Digest";
  const withoutTag = image.split(":")[0];
  const parts = withoutTag.split("/");
  if (parts.length >= 2) {
    // e.g. acme/broker-service -> acme, ghcr.io/org/app -> org
    return parts.length === 2 ? parts[0] : parts[1];
  }
  return parts[0];
}

function matchesCustomGroup(g: ContainerGroup, c: ContainerSummary): boolean {
  if (g.containerNames?.some((n) => n.toLowerCase() === c.name.toLowerCase())) {
    return true;
  }
  const haystack = `${c.name} ${c.image} ${c.composeProject}`.toLowerCase();
  return (g.matchPatterns ?? []).some((p) => {
    const pat = p.trim().toLowerCase();
    return pat !== "" && haystack.includes(pat);
  });
}

const filteredContainers = computed(() => {
  const q = search.value.trim().toLowerCase();
  return props.containers.filter((c) => {
    if (stateFilter.value === "running" && c.state !== "running") return false;
    if (stateFilter.value === "stopped" && c.state === "running") return false;
    if (!q) return true;
    return (
      c.name.toLowerCase().includes(q) ||
      c.image.toLowerCase().includes(q) ||
      c.composeProject.toLowerCase().includes(q) ||
      c.state.toLowerCase().includes(q) ||
      c.ports?.some((p) => p.toLowerCase().includes(q))
    );
  });
});

interface RenderedGroup {
  name: string;
  items: ContainerSummary[];
  customGroup?: ContainerGroup;
}

const groupedStacks = computed<RenderedGroup[]>(() => {
  if (groupMode.value === "custom") {
    const matchedIds = new Set<string>();
    const result: RenderedGroup[] = [];

    for (const grp of props.customGroups) {
      const items = filteredContainers.value.filter((c) =>
        matchesCustomGroup(grp, c)
      );
      items.forEach((c) => matchedIds.add(c.id));
      result.push({ name: grp.name, items, customGroup: grp });
    }

    const ungrouped = filteredContainers.value.filter(
      (c) => !matchedIds.has(c.id)
    );
    if (ungrouped.length > 0 || result.length === 0) {
      result.push({ name: "Ungrouped", items: ungrouped });
    }
    return result;
  }

  const buckets = new Map<string, ContainerSummary[]>();
  const standalone: ContainerSummary[] = [];

  for (const c of filteredContainers.value) {
    const key =
      groupMode.value === "image"
        ? extractImageGroup(c.image)
        : c.composeProject;

    if (key) {
      const group = buckets.get(key) ?? [];
      group.push(c);
      buckets.set(key, group);
    } else {
      standalone.push(c);
    }
  }

  const result: RenderedGroup[] = Array.from(buckets.entries()).map(
    ([name, items]) => ({ name, items })
  );

  if (standalone.length > 0) {
    result.push({ name: "Standalone Containers", items: standalone });
  }

  return result;
});
</script>

<template>
  <div class="flex h-full flex-col">
    <!-- Header -->
    <header class="flex flex-wrap items-center justify-between gap-3 border-b border-border-subtle px-6 py-4">
      <div>
        <h1 class="text-base font-semibold text-zinc-100">{{ t("containers", "title") }}</h1>
        <p class="text-xs text-zinc-500">
          {{ t("containers", "subtitle") }}
        </p>
      </div>

      <div class="flex items-center gap-2">
        <!-- Search -->
        <div class="relative">
          <Search class="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-zinc-500" />
          <input
            v-model="search"
            type="text"
            :placeholder="t('containers', 'searchPlaceholder')"
            class="w-56 rounded-lg border border-border-subtle bg-surface-elevated py-1.5 pr-7 pl-8 text-xs text-zinc-200 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
          />
          <button
            v-if="search"
            type="button"
            title="Clear search"
            class="absolute top-1.5 right-1.5 rounded p-0.5 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200"
            @click="search = ''"
          >
            <X class="h-3.5 w-3.5" />
          </button>
        </div>

        <!-- View Toggle: List | 2D Map -->
        <div class="flex rounded-lg border border-border-subtle bg-surface-elevated p-0.5">
          <button
            type="button"
            title="List view"
            class="rounded-md p-1 transition"
            :class="viewMode === 'list' ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:text-zinc-200'"
            @click="viewMode = 'list'"
          >
            <List class="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            title="2D Connectivity Map"
            class="rounded-md p-1 transition"
            :class="viewMode === 'map' ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:text-zinc-200'"
            @click="viewMode = 'map'"
          >
            <Network class="h-3.5 w-3.5" />
          </button>
        </div>

        <!-- Collapse / Expand All -->
        <button
          v-if="viewMode === 'list'"
          type="button"
          :title="allCollapsed ? 'Expand all groups' : 'Collapse all groups'"
          class="rounded-lg border border-border-subtle bg-surface-elevated p-1.5 text-zinc-400 transition-all duration-200 hover:bg-zinc-800 hover:text-zinc-100 active:scale-95"
          @click="toggleCollapseAll"
        >
          <ChevronsUpDown
            class="h-4 w-4 transition-transform duration-200"
            :class="allCollapsed ? 'rotate-180 text-sky-400' : ''"
          />
        </button>

        <!-- View & Filter Popover -->
        <div class="relative">
          <button
            type="button"
            class="flex items-center gap-1.5 rounded-lg border border-border-subtle bg-surface-elevated px-2.5 py-1.5 text-xs font-medium text-zinc-300 transition hover:bg-zinc-800"
            @click="filterMenuOpen = !filterMenuOpen; newMenuOpen = false"
          >
            <SlidersHorizontal class="h-3.5 w-3.5 text-zinc-400" />
            <span>{{ groupMode }} • {{ stateFilter }}</span>
          </button>
          <div
            v-if="filterMenuOpen"
            class="absolute right-0 z-30 mt-1.5 w-52 space-y-3 rounded-xl border border-border-subtle bg-surface-elevated p-3 shadow-2xl"
          >
            <div>
              <div class="mb-1 text-[10px] font-semibold uppercase tracking-wider text-zinc-500">
                Group By
              </div>
              <div class="flex rounded-lg border border-border-subtle bg-surface p-0.5 text-xs">
                <button
                  v-for="mode in ([
                    { id: 'stack', label: t('containers', 'modeStack') },
                    { id: 'image', label: t('containers', 'modeImage') },
                    { id: 'custom', label: t('containers', 'modeCustom') },
                  ] as const)"
                  :key="mode.id"
                  type="button"
                  class="flex-1 rounded-md py-1 transition"
                  :class="groupMode === mode.id ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:text-zinc-200'"
                  @click="groupMode = mode.id; filterMenuOpen = false"
                >
                  {{ mode.label }}
                </button>
              </div>
            </div>
            <div>
              <div class="mb-1 text-[10px] font-semibold uppercase tracking-wider text-zinc-500">
                Status
              </div>
              <div class="flex rounded-lg border border-border-subtle bg-surface p-0.5 text-xs">
                <button
                  v-for="tab in (['all', 'running', 'stopped'] as const)"
                  :key="tab"
                  type="button"
                  class="flex-1 rounded-md py-1 capitalize transition"
                  :class="stateFilter === tab ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-400 hover:text-zinc-200'"
                  @click="stateFilter = tab; filterMenuOpen = false"
                >
                  {{ tab }}
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Unified + New Dropdown -->
        <div class="relative">
          <button
            type="button"
            class="flex items-center gap-1.5 rounded-lg bg-sky-500/20 px-3 py-1.5 text-xs font-medium text-sky-200 ring-1 ring-sky-500/40 transition hover:bg-sky-500/30"
            @click="newMenuOpen = !newMenuOpen; filterMenuOpen = false"
          >
            <Plus class="h-3.5 w-3.5" />
            New
          </button>
          <div
            v-if="newMenuOpen"
            class="absolute right-0 z-30 mt-1.5 w-44 rounded-xl border border-border-subtle bg-surface-elevated p-1 shadow-2xl"
          >
            <button
              type="button"
              :disabled="!runtimeRunning"
              class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-zinc-200 hover:bg-zinc-800 disabled:opacity-40"
              @click="newMenuOpen = false; createModalOpen = true"
            >
              <Plus class="h-3.5 w-3.5 text-sky-400" />
              {{ t("containers", "newContainer") }}
            </button>
            <button
              type="button"
              class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-zinc-200 hover:bg-zinc-800"
              @click="newMenuOpen = false; openCreateGroup()"
            >
              <FolderPlus class="h-3.5 w-3.5 text-sky-400" />
              {{ t("containers", "newGroup") }}
            </button>
          </div>
        </div>
      </div>
    </header>

    <!-- Body -->
    <div class="flex-1 overflow-y-auto p-6">
      <div v-if="!runtimeRunning" class="py-10">
        <OnboardingCard />
      </div>

      <div
        v-else-if="groupedStacks.length === 0"
        class="flex h-64 flex-col items-center justify-center rounded-xl border border-dashed border-border-subtle text-center"
      >
        <p class="text-sm font-medium text-zinc-300">No containers found</p>
        <p class="mt-1 text-xs text-zinc-500">
          Try clearing your filter or start a container with Docker / Compose.
        </p>
      </div>

      <ContainersMapView
        v-else-if="viewMode === 'map'"
        :groups="groupedStacks"
        :container-stats="containerStats"
        @open-drawer="(c, tab) => emit('open-drawer', c, tab)"
      />

      <div v-else class="space-y-4">
        <section
          v-for="group in groupedStacks"
          :key="group.name"
          class="rounded-xl border border-border-subtle bg-surface-elevated"
        >
          <div
            class="flex items-center justify-between border-border-subtle bg-surface-panel/60 px-4 py-2.5"
            :class="collapsedGroups[group.name] ? 'rounded-xl' : 'rounded-t-xl border-b'"
          >
            <button
              type="button"
              class="flex items-center gap-2 text-left transition hover:text-white"
              @click="toggleGroup(group.name)"
            >
              <ChevronDown
                class="h-3.5 w-3.5 text-zinc-500 transition-transform duration-200"
                :class="collapsedGroups[group.name] ? '-rotate-90' : 'rotate-0'"
              />
              <Layers class="h-3.5 w-3.5 text-sky-400" />
              <span class="text-xs font-semibold tracking-wide text-zinc-200">
                {{ group.name }}
              </span>
              <span class="rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-[10px] text-zinc-400">
                {{ group.items.length }}
              </span>
              <span
                v-if="pendingAction?.target === `group:${group.name}`"
                class="inline-flex items-center gap-1 rounded-md bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-300"
              >
                <Loader2 class="h-3 w-3 animate-spin" />
                {{ pendingAction.action }}
              </span>
            </button>

            <!-- Batch Group Actions -->
            <div class="flex items-center gap-1">
              <template v-if="group.items.length > 0">
                <button
                  type="button"
                  title="Start All in Group"
                  :disabled="pendingAction?.target === `group:${group.name}`"
                  class="rounded-md px-2 py-1 text-[11px] font-medium text-zinc-400 transition hover:bg-emerald-500/15 hover:text-emerald-300 disabled:opacity-40"
                  @click.stop="requestBatchAction(group.name, group.items, 'start')"
                >
                  Start All
                </button>
                <button
                  type="button"
                  title="Stop All in Group"
                  :disabled="pendingAction?.target === `group:${group.name}`"
                  class="rounded-md px-2 py-1 text-[11px] font-medium text-zinc-400 transition hover:bg-amber-500/15 hover:text-amber-300 disabled:opacity-40"
                  @click.stop="requestBatchAction(group.name, group.items, 'stop')"
                >
                  Stop All
                </button>
                <button
                  type="button"
                  title="Restart All in Group"
                  :disabled="pendingAction?.target === `group:${group.name}`"
                  class="rounded-md px-2 py-1 text-[11px] font-medium text-zinc-400 transition hover:bg-zinc-800 hover:text-zinc-100 disabled:opacity-40"
                  @click.stop="requestBatchAction(group.name, group.items, 'restart')"
                >
                  Restart All
                </button>
              </template>

              <template v-if="group.customGroup">
                <button
                  type="button"
                  title="Edit Group"
                  class="rounded-md p-1 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200"
                  @click.stop="openEditGroup(group.customGroup)"
                >
                  <Pencil class="h-3.5 w-3.5" />
                </button>
                <button
                  type="button"
                  title="Delete Group"
                  :disabled="pendingAction?.target === `group-delete:${group.customGroup.id}`"
                  class="rounded-md p-1 text-zinc-500 hover:bg-red-500/15 hover:text-red-400 disabled:opacity-60"
                  @click.stop="deleteGroup(group.customGroup.id)"
                >
                  <Loader2
                    v-if="pendingAction?.target === `group-delete:${group.customGroup.id}`"
                    class="h-3.5 w-3.5 animate-spin"
                  />
                  <Trash2 v-else class="h-3.5 w-3.5" />
                </button>
              </template>
            </div>
          </div>

          <div v-show="!collapsedGroups[group.name]" class="divide-y divide-border-subtle">
            <div
              v-for="c in visibleGroupItems(group)"
              :key="c.id"
              v-memo="[
                c.state,
                c.status,
                c.health,
                c.name,
                c.image,
                props.containerStats[c.id]?.cpuPercent,
                props.containerStats[c.id]?.memoryUsage,
                openRowMenuId === c.id,
                props.pendingAction?.target === c.id,
              ]"
              class="flex items-center justify-between gap-4 px-4 py-3 transition last:rounded-b-xl hover:bg-zinc-900/60"
              :class="openRowMenuId === c.id ? 'relative z-20' : 'dd-container-row'"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2.5">
                  <span
                    class="h-2 w-2 shrink-0 rounded-full"
                    :class="
                      c.state === 'running'
                        ? 'bg-status-running'
                        : 'bg-status-stopped'
                    "
                  />
                  <span class="truncate text-sm font-medium text-zinc-100">
                    {{ c.name }}
                  </span>
                  <span class="font-mono text-[11px] text-zinc-500">
                    {{ c.shortId }}
                  </span>
                  <span
                    v-if="c.health"
                    class="rounded px-1.5 py-0.5 font-mono text-[10px] font-medium"
                    :class="
                      c.health === 'healthy'
                        ? 'bg-emerald-500/15 text-emerald-300'
                        : c.health === 'unhealthy'
                          ? 'bg-red-500/15 text-red-300'
                          : 'bg-amber-500/15 text-amber-300'
                    "
                  >
                    {{ c.health }}
                  </span>
                  <span
                    v-if="c.state === 'running' && containerStats[c.id]"
                    class="inline-flex items-center gap-1.5 rounded-md border border-border-subtle bg-surface px-1.5 py-0.5 font-mono text-[10px] text-zinc-300"
                  >
                    <span class="text-emerald-400">
                      {{ containerStats[c.id].cpuPercent.toFixed(1) }}% CPU
                    </span>
                    <span class="text-zinc-600">•</span>
                    <span class="text-sky-300">
                      {{ formatMemMB(containerStats[c.id].memoryUsage) }}
                    </span>
                  </span>
                  <span
                    v-if="pendingAction?.target === c.id"
                    class="inline-flex items-center gap-1 rounded-md bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-300 ring-1 ring-sky-500/30"
                  >
                    <Loader2 class="h-3 w-3 animate-spin" />
                    {{ pendingAction?.action }}
                  </span>
                </div>
                <div class="mt-1 flex flex-wrap items-center gap-2 text-xs text-zinc-400">
                  <span
                    class="truncate font-mono text-[11px] text-zinc-400"
                    :title="c.image"
                  >
                    {{ formatImageLabel(c.image) }}
                  </span>
                  <span class="text-zinc-700">•</span>
                  <span class="text-[11px] text-zinc-500">{{ c.status }}</span>
                  <span
                    v-for="port in c.ports"
                    :key="port"
                    class="rounded bg-zinc-800/80 px-1.5 py-0.5 font-mono text-[10px] text-sky-300"
                  >
                    {{ port }}
                  </span>
                </div>
              </div>

              <!-- Actions (minimal: Start/Stop + Terminal + More menu) -->
              <div class="relative flex shrink-0 items-center gap-1">
                <button
                  v-if="c.state !== 'running'"
                  type="button"
                  title="Start"
                  :disabled="pendingAction?.target === c.id"
                  class="rounded-md p-1.5 text-zinc-400 transition hover:bg-emerald-500/15 hover:text-emerald-400 disabled:opacity-40"
                  @click="requestSingleAction(c, 'start')"
                >
                  <Play class="h-4 w-4" />
                </button>
                <button
                  v-else
                  type="button"
                  title="Stop"
                  :disabled="pendingAction?.target === c.id"
                  class="rounded-md p-1.5 text-zinc-400 transition hover:bg-amber-500/15 hover:text-amber-400 disabled:opacity-40"
                  @click="requestSingleAction(c, 'stop')"
                >
                  <Square class="h-4 w-4" />
                </button>
                <button
                  type="button"
                  title="Logs & Shell"
                  class="rounded-md p-1.5 text-zinc-400 transition hover:bg-zinc-800 hover:text-zinc-100"
                  @click="emit('open-drawer', c, 'logs')"
                >
                  <Terminal class="h-4 w-4" />
                </button>
                <button
                  type="button"
                  title="More actions"
                  class="rounded-md p-1.5 text-zinc-400 transition hover:bg-zinc-800 hover:text-zinc-100"
                  @click="openRowMenuId = openRowMenuId === c.id ? null : c.id"
                >
                  <MoreHorizontal class="h-4 w-4" />
                </button>

                <div
                  v-if="openRowMenuId === c.id"
                  class="absolute top-full right-0 z-30 mt-1 w-40 rounded-xl border border-border-subtle bg-surface-elevated p-1 shadow-2xl"
                >
                  <button
                    type="button"
                    class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs text-zinc-200 hover:bg-zinc-800"
                    @click="openRowMenuId = null; emit('open-drawer', c, 'inspect')"
                  >
                    <Info class="h-3.5 w-3.5 text-zinc-400" /> Inspect
                  </button>
                  <button
                    type="button"
                    class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs text-zinc-200 hover:bg-zinc-800"
                    @click="openRowMenuId = null; requestRebuild(c)"
                  >
                    <Hammer class="h-3.5 w-3.5 text-sky-400" /> Rebuild
                  </button>
                  <button
                    type="button"
                    class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs text-zinc-200 hover:bg-zinc-800"
                    @click="openRowMenuId = null; requestSingleAction(c, 'restart')"
                  >
                    <RotateCw class="h-3.5 w-3.5 text-amber-400" /> Restart
                  </button>
                  <button
                    type="button"
                    class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs text-red-300 hover:bg-red-500/15"
                    @click="openRowMenuId = null; requestSingleAction(c, 'remove')"
                  >
                    <Trash2 class="h-3.5 w-3.5" /> Remove
                  </button>
                </div>
              </div>
            </div>
            <div
              v-if="hiddenGroupCount(group) > 0"
              class="flex items-center justify-between gap-3 rounded-b-xl bg-zinc-950/50 px-4 py-2.5 text-xs text-zinc-400"
            >
              <span>
                Showing {{ visibleGroupItems(group).length }} of {{ group.items.length }} containers
              </span>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="rounded-md border border-border-subtle bg-zinc-900 px-2.5 py-1 font-medium text-zinc-200 transition hover:bg-zinc-800"
                  @click="expandGroupLimit(group.name, group.items.length)"
                >
                  Show +{{ Math.min(100, hiddenGroupCount(group)) }}
                </button>
                <button
                  type="button"
                  class="rounded-md border border-border-subtle bg-zinc-900 px-2.5 py-1 font-medium text-zinc-300 transition hover:bg-zinc-800"
                  @click="showAllInGroup(group.name, group.items.length)"
                >
                  Show all ({{ hiddenGroupCount(group) }} remaining)
                </button>
              </div>
            </div>
          </div>
        </section>
      </div>
    </div>

    <!-- Create Container Modal -->
    <CreateContainerModal
      :open="createModalOpen"
      :creating="pendingAction?.target === 'container-create'"
      @create="handleCreateContainer"
      @cancel="createModalOpen = false"
    />

    <!-- Custom Group Modal -->
    <GroupModal
      :open="groupModalOpen"
      :initial-group="editingGroup"
      :containers="containers"
      :saving="pendingAction?.target === 'group-save'"
      @save="handleSaveGroup"
      @cancel="groupModalOpen = false"
    />

    <!-- Confirmation Dialog -->
    <ConfirmDialog
      :open="Boolean(confirmRequest)"
      :title="confirmRequest?.title ?? ''"
      :description="confirmRequest?.description ?? ''"
      :confirm-label="confirmRequest?.confirmLabel ?? 'Confirm'"
      :variant="confirmRequest?.variant ?? 'primary'"
      :loading="isModalLoading"
      @confirm="confirmAction"
      @cancel="confirmRequest = null"
    />
  </div>
</template>

<style scoped>
.dd-container-row {
  content-visibility: auto;
  contain-intrinsic-size: auto 58px;
}
</style>
