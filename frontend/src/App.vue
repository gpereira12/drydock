<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref } from "vue";
import AppSidebar from "./components/AppSidebar.vue";
import ContainersView from "./components/ContainersView.vue";
import StorageView from "./components/StorageView.vue";
import BuildsView from "./components/BuildsView.vue";
import ContainerDrawer, { type DrawerTab } from "./components/ContainerDrawer.vue";
import CommandPalette from "./components/CommandPalette.vue";
import ExtensionsModal from "./components/ExtensionsModal.vue";
import { useDrydock } from "./composables/useDrydock";
import type { ContainerSummary } from "../bindings/drydock/internal/domain/models.js";

const DockwatchView = defineAsyncComponent(
  () => import("./components/DockwatchView.vue")
);

const {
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
} = useDrydock();

const drawerContainer = ref<ContainerSummary | null>(null);
const drawerTab = ref<DrawerTab>("logs");
const paletteOpen = ref(false);
const extensionsModalOpen = ref(false);

function openDrawer(container: ContainerSummary, tab: DrawerTab) {
  drawerContainer.value = container;
  drawerTab.value = tab;
}

async function handleRebuildContainer(container: ContainerSummary) {
  activeTab.value = "builds";
  if (container.composeWorkingDir && container.composeService) {
    await startBuild({
      mode: "compose",
      contextDir: container.composeWorkingDir,
      file: container.composeConfigFile || "",
      tag: container.composeService,
      service: container.composeService,
      noCache: false,
    });
  }
}

async function handleCopyMcp() {
  const json = await getMCPConfig();
  await navigator.clipboard.writeText(json);
}

async function handleAddWorktreeFolder() {
  const dir = await pickDirectory();
  if (!dir) return;
  const first = customGroups.value[0];
  if (first) {
    const nextDirs = Array.from(new Set([...(first.rootDirs ?? []), dir]));
    await saveGroup({ ...first, rootDirs: nextDirs });
  } else {
    await saveGroup({
      id: "",
      name: "Workspace",
      matchPatterns: [],
      containerNames: [],
      mcpPolicy: "read-write",
      rootDirs: [dir],
    });
  }
  await refreshDockwatch();
}

function onGlobalKeyDown(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
    e.preventDefault();
    paletteOpen.value = !paletteOpen.value;
  }
}

onMounted(() => window.addEventListener("keydown", onGlobalKeyDown));
onUnmounted(() => window.removeEventListener("keydown", onGlobalKeyDown));

const runningCount = computed(
  () => containers.value.filter((c) => c.state === "running").length
);
</script>

<template>
  <div class="flex h-screen w-screen overflow-hidden bg-surface text-zinc-100">
    <AppSidebar
      v-model:activeTab="activeTab"
      :runtime="runtime"
      :contexts="contexts"
      :update-info="updateInfo"
      :container-count="containers.length"
      :running-count="runningCount"
      :colima-busy="pendingAction?.target === 'colima'"
      :refreshing="refreshing"
      :has-external-changes="hasExternalChanges"
      :show-dockwatch="anyDockwatchTabEnabled"
      :get-mcp-config="getMCPConfig"
      @toggle-colima="toggleColima"
      @switch-context="switchContext"
      @open-palette="paletteOpen = true"
      @open-extensions="extensionsModalOpen = true"
      @open-update="openReleasePage"
      @refresh="manualRefresh"
    />

    <main class="flex min-w-0 flex-1 flex-col overflow-hidden">
      <div
        v-if="errorMessage"
        class="border-b border-red-500/30 bg-red-500/10 px-6 py-2 text-xs text-red-300"
      >
        {{ errorMessage }}
      </div>

      <ContainersView
        v-if="activeTab === 'containers'"
        :containers="containers"
        :container-stats="containerStats"
        :custom-groups="customGroups"
        :pending-action="pendingAction"
        :runtime-running="Boolean(runtime?.running)"
        :fetch-logs="fetchLogs"
        :run-action="runContainerAction"
        :run-batch-action="runBatchAction"
        :save-group="saveGroup"
        :delete-group="deleteGroup"
        :create-container="createContainer"
        @open-drawer="openDrawer"
        @rebuild="handleRebuildContainer"
      />

      <StorageView
        v-else-if="activeTab === 'storage'"
        :disk-usage="diskUsage"
        :images="images"
        :volumes="volumes"
        :prune-feedback="pruneFeedback"
        :pending-action="pendingAction"
        :run-prune-selective="pruneSelective"
        :remove-image="removeImage"
        :remove-volume="removeVolume"
      />

      <BuildsView
        v-else-if="activeTab === 'builds'"
        :builds="builds"
        :live-logs="liveBuildLogs"
        :starting="pendingAction?.target === 'build-start'"
        :pick-directory="pickDirectory"
        :start-build="startBuild"
        :cancel-build="cancelBuild"
      />

      <DockwatchView
        v-else-if="activeTab === 'dockwatch' && anyDockwatchTabEnabled"
        :snapshot="dockwatchSnapshot"
        :loading="dockwatchLoading"
        :dockwatch-enabled="dockwatchEnabled"
        :worktrees-enabled="worktreesEnabled"
        :pending-target="pendingAction?.target"
        @refresh="refreshDockwatch"
        @open-url="openLocalPort"
        @kill-process="killLocalProcess"
        @stop-emulator="stopEmulator"
        @remove-worktree="removeWorktree"
        @add-folder="handleAddWorktreeFolder"
      />
    </main>

    <ExtensionsModal
      :open="extensionsModalOpen"
      :extensions="extensions"
      :busy-id="pendingAction?.target"
      @toggle="toggleExtension"
      @close="extensionsModalOpen = false"
    />

    <ContainerDrawer
      :container="drawerContainer"
      :initial-tab="drawerTab"
      :fetch-logs="fetchLogs"
      :inspect-container="inspectContainer"
      :get-terminal-session="getTerminalSession"
      @close="drawerContainer = null"
    />

    <CommandPalette
      :open="paletteOpen"
      :containers="containers"
      @close="paletteOpen = false"
      @navigate="activeTab = $event"
      @open-drawer="openDrawer"
      @copy-mcp="handleCopyMcp"
    />
  </div>
</template>
