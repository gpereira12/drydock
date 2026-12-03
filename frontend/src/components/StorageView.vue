<script setup lang="ts">
import { computed, reactive, ref } from "vue";
import {
  Trash2,
  HardDrive,
  Layers,
  Database,
  Package,
  Loader2,
} from "lucide-vue-next";
import ConfirmDialog from "./ConfirmDialog.vue";
import { useI18n } from "../composables/useI18n";
import type {
  DiskUsage,
  ImageSummary,
  PruneOptions,
  PruneResult,
  VolumeSummary,
} from "../../bindings/drydock/internal/domain/models.js";
import type { PendingAction } from "../composables/useDrydock";

type StorageTab = "overview" | "images" | "volumes";

const props = defineProps<{
  diskUsage: DiskUsage | null;
  images: ImageSummary[];
  volumes: VolumeSummary[];
  pruneFeedback: PruneResult | null;
  pendingAction: PendingAction | null;
  runPruneSelective: (opts: PruneOptions) => Promise<boolean>;
  removeImage: (id: string) => Promise<boolean>;
  removeVolume: (name: string) => Promise<boolean>;
}>();

const { t } = useI18n();
const subTab = ref<StorageTab>("overview");

const pruneOpts = reactive<PruneOptions>({
  containers: true,
  images: true,
  volumes: false,
  buildCache: true,
});

interface ConfirmState {
  title: string;
  description: string;
  confirmLabel: string;
  targetKey: string;
  execute: () => Promise<boolean>;
}

const confirmState = ref<ConfirmState | null>(null);

const isConfirmLoading = computed(() => {
  if (!confirmState.value || !props.pendingAction) return false;
  return props.pendingAction.target === confirmState.value.targetKey;
});

const hasAnyPruneSelected = computed(
  () =>
    pruneOpts.containers ||
    pruneOpts.images ||
    pruneOpts.volumes ||
    pruneOpts.buildCache
);

function requestPrune() {
  const selected: string[] = [];
  if (pruneOpts.containers) selected.push("stopped containers");
  if (pruneOpts.images) selected.push("dangling images");
  if (pruneOpts.volumes) selected.push("unused volumes");
  if (pruneOpts.buildCache) selected.push("BuildKit cache");

  confirmState.value = {
    title: "Prune selected resources",
    description: `This will permanently remove: ${selected.join(", ")}. Active containers and their attached volumes will not be touched.`,
    confirmLabel: "Prune Selected",
    targetKey: "prune",
    execute: () => props.runPruneSelective({ ...pruneOpts }),
  };
}

function requestDeleteImage(img: ImageSummary) {
  const label = img.repoTags?.[0] || img.shortId;
  confirmState.value = {
    title: "Remove image",
    description: `Force-remove image '${label}' (${formatBytes(img.size)})?`,
    confirmLabel: "Remove Image",
    targetKey: `image:${img.id}`,
    execute: () => props.removeImage(img.id),
  };
}

function requestDeleteVolume(vol: VolumeSummary) {
  confirmState.value = {
    title: "Remove volume",
    description: `Permanently delete volume '${vol.name}'? All data stored inside this volume will be lost.`,
    confirmLabel: "Remove Volume",
    targetKey: `volume:${vol.name}`,
    execute: () => props.removeVolume(vol.name),
  };
}

async function handleConfirm() {
  if (!confirmState.value) return;
  await confirmState.value.execute();
  confirmState.value = null;
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const idx = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  const value = bytes / Math.pow(1024, idx);
  return `${value.toFixed(value >= 10 || idx === 0 ? 1 : 2)} ${units[idx]}`;
}

const breakdown = computed(() => {
  const du = props.diskUsage;
  if (!du) return [];
  const total = Math.max(du.totalSize, 1);
  return [
    {
      id: "images" as const,
      label: t("storage", "imagesLabel"),
      size: du.imagesSize,
      count: t("storage", "imagesCount", { count: du.imagesCount }),
      pct: Math.round((du.imagesSize / total) * 100),
      color: "bg-sky-500",
      icon: Layers,
      targetTab: "images" as StorageTab | null,
    },
    {
      id: "containers" as const,
      label: t("storage", "containersLabel"),
      size: du.containersSize,
      count: t("storage", "containersCount", { count: du.containersCount }),
      pct: Math.round((du.containersSize / total) * 100),
      color: "bg-emerald-500",
      icon: Package,
      targetTab: null as StorageTab | null,
    },
    {
      id: "volumes" as const,
      label: t("storage", "volumesLabel"),
      size: du.volumesSize,
      count: t("storage", "volumesCount", { count: du.volumesCount }),
      pct: Math.round((du.volumesSize / total) * 100),
      color: "bg-amber-500",
      icon: Database,
      targetTab: "volumes" as StorageTab | null,
    },
    {
      id: "buildCache" as const,
      label: t("storage", "buildCache"),
      size: du.buildCacheSize,
      count: t("storage", "buildKitCache"),
      pct: Math.round((du.buildCacheSize / total) * 100),
      color: "bg-violet-500",
      icon: HardDrive,
      targetTab: null as StorageTab | null,
    },
  ];
});
</script>

<template>
  <div class="flex h-full flex-col">
    <header class="flex flex-wrap items-center justify-between gap-3 border-b border-border-subtle px-6 py-4">
      <div>
        <h1 class="text-base font-semibold text-zinc-100">{{ t("storage", "title") }}</h1>
        <p class="text-xs text-zinc-500">
          {{ t("storage", "subtitle") }}
        </p>
      </div>

      <div class="flex rounded-lg border border-border-subtle bg-surface-elevated p-0.5 text-xs">
        <button
          v-for="tab in ([
            { id: 'overview', label: t('storage', 'tabOverview') },
            { id: 'images', label: t('storage', 'tabImages', { count: images.length }) },
            { id: 'volumes', label: t('storage', 'tabVolumes', { count: volumes.length }) },
          ] as const)"
          :key="tab.id"
          type="button"
          class="rounded-md px-3 py-1 transition"
          :class="
            subTab === tab.id
              ? 'bg-sky-500/20 text-sky-300'
              : 'text-zinc-400 hover:text-zinc-200'
          "
          @click="subTab = tab.id"
        >
          {{ tab.label }}
        </button>
      </div>
    </header>

    <div class="flex-1 overflow-y-auto p-6 space-y-6">
      <!-- Prune feedback banner -->
      <div
        v-if="pruneFeedback"
        class="rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-300"
      >
        {{ pruneFeedback.summary }} Reclaimed
        <span class="font-semibold">{{ formatBytes(pruneFeedback.spaceReclaimed) }}</span>.
      </div>

      <!-- OVERVIEW & SELECTIVE PRUNE -->
      <template v-if="subTab === 'overview'">
        <div class="rounded-xl border border-border-subtle bg-surface-elevated p-5">
          <div class="flex items-baseline justify-between">
            <span class="text-xs font-medium text-zinc-400">{{ t("storage", "totalDisk") }}</span>
            <span class="font-mono text-2xl font-semibold text-zinc-100">
              {{ formatBytes(diskUsage?.totalSize ?? 0) }}
            </span>
          </div>

          <div class="mt-3.5 flex h-2.5 w-full overflow-hidden rounded-full bg-zinc-900">
            <div
              v-for="item in breakdown"
              :key="item.id"
              :class="item.color"
              :style="{ width: `${item.pct}%` }"
              :title="`${item.label}: ${formatBytes(item.size)} (${item.pct}%)`"
            />
          </div>

          <div class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-[11px] text-zinc-400">
            <div v-for="item in breakdown" :key="item.id" class="flex items-center gap-1.5">
              <span class="h-2 w-2 rounded-full" :class="item.color" />
              <span>{{ item.label }}</span>
              <span class="font-mono text-zinc-500">{{ item.pct }}%</span>
            </div>
          </div>
        </div>

        <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <div
            v-for="item in breakdown"
            :key="item.id"
            class="rounded-xl border border-border-subtle bg-surface-elevated p-4 transition"
            :class="item.targetTab ? 'cursor-pointer hover:border-sky-500/40' : ''"
            @click="item.targetTab && (subTab = item.targetTab)"
          >
            <div class="flex items-center justify-between">
              <div class="flex items-center gap-2">
                <span class="h-2 w-2 rounded-full" :class="item.color" />
                <span class="text-xs font-medium text-zinc-300">{{ item.label }}</span>
              </div>
              <component :is="item.icon" class="h-3.5 w-3.5 text-zinc-500" />
            </div>
            <div class="mt-3 font-mono text-lg font-semibold text-zinc-100">
              {{ formatBytes(item.size) }}
            </div>
            <div class="mt-1 flex items-center justify-between text-[11px] text-zinc-500">
              <span>{{ item.count }}</span>
              <span class="font-mono">{{ item.pct }}%</span>
            </div>
          </div>
        </div>

        <!-- Selective Prune Controls -->
        <div class="rounded-xl border border-border-subtle bg-surface-elevated p-5">
          <div class="flex flex-wrap items-center justify-between gap-4">
            <div>
              <h2 class="text-xs font-semibold text-zinc-200">{{ t("storage", "selectivePrune") }}</h2>
              <p class="mt-0.5 text-[11px] text-zinc-500">
                {{ t("storage", "selectivePruneDesc") }}
              </p>
            </div>
            <button
              type="button"
              :disabled="!hasAnyPruneSelected || pendingAction?.target === 'prune'"
              class="flex items-center gap-2 rounded-lg bg-red-500/15 px-3.5 py-2 text-xs font-medium text-red-300 ring-1 ring-red-500/30 transition hover:bg-red-500/25 disabled:opacity-50"
              @click="requestPrune"
            >
              <Loader2 v-if="pendingAction?.target === 'prune'" class="h-3.5 w-3.5 animate-spin" />
              <Trash2 v-else class="h-3.5 w-3.5" />
              {{ pendingAction?.target === "prune" ? t("storage", "pruning") : t("storage", "pruneSelected") }}
            </button>
          </div>

          <div class="mt-4 grid grid-cols-2 gap-2.5 sm:grid-cols-4">
            <label
              class="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-xs transition"
              :class="pruneOpts.containers ? 'border-sky-500/40 bg-sky-500/10 text-zinc-100' : 'border-border-subtle bg-surface text-zinc-400'"
            >
              <input v-model="pruneOpts.containers" type="checkbox" class="rounded border-zinc-700 bg-zinc-900 text-sky-500" />
              {{ t("storage", "stoppedContainers") }}
            </label>
            <label
              class="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-xs transition"
              :class="pruneOpts.images ? 'border-sky-500/40 bg-sky-500/10 text-zinc-100' : 'border-border-subtle bg-surface text-zinc-400'"
            >
              <input v-model="pruneOpts.images" type="checkbox" class="rounded border-zinc-700 bg-zinc-900 text-sky-500" />
              {{ t("storage", "danglingImages") }}
            </label>
            <label
              class="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-xs transition"
              :class="pruneOpts.volumes ? 'border-amber-500/40 bg-amber-500/10 text-zinc-100' : 'border-border-subtle bg-surface text-zinc-400'"
            >
              <input v-model="pruneOpts.volumes" type="checkbox" class="rounded border-zinc-700 bg-zinc-900 text-amber-500" />
              {{ t("storage", "unusedVolumes") }}
            </label>
            <label
              class="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-xs transition"
              :class="pruneOpts.buildCache ? 'border-sky-500/40 bg-sky-500/10 text-zinc-100' : 'border-border-subtle bg-surface text-zinc-400'"
            >
              <input v-model="pruneOpts.buildCache" type="checkbox" class="rounded border-zinc-700 bg-zinc-900 text-sky-500" />
              {{ t("storage", "buildCache") }}
            </label>
          </div>
        </div>
      </template>

      <!-- IMAGES TAB -->
      <section
        v-else-if="subTab === 'images'"
        class="overflow-hidden rounded-xl border border-border-subtle bg-surface-elevated"
      >
        <div v-if="images.length === 0" class="p-8 text-center text-xs text-zinc-500">
          {{ t("storage", "noImages") }}
        </div>
        <div v-else class="divide-y divide-border-subtle">
          <div
            v-for="img in images"
            :key="img.id"
            class="flex items-center justify-between gap-4 px-4 py-3 hover:bg-zinc-900/60"
          >
            <div class="min-w-0">
              <div class="truncate font-mono text-xs font-medium text-zinc-100">
                {{ img.repoTags?.[0] || "<none>:<none>" }}
              </div>
              <div class="mt-0.5 flex items-center gap-2 font-mono text-[11px] text-zinc-500">
                <span>{{ img.shortId }}</span>
                <span>•</span>
                <span>{{ formatBytes(img.size) }}</span>
              </div>
            </div>
            <button
              type="button"
              title="Remove image"
              :disabled="pendingAction?.target === `image:${img.id}`"
              class="rounded-md p-1.5 text-zinc-400 transition hover:bg-red-500/15 hover:text-red-400 disabled:opacity-40"
              @click="requestDeleteImage(img)"
            >
              <Loader2
                v-if="pendingAction?.target === `image:${img.id}`"
                class="h-4 w-4 animate-spin"
              />
              <Trash2 v-else class="h-4 w-4" />
            </button>
          </div>
        </div>
      </section>

      <!-- VOLUMES TAB -->
      <section
        v-else
        class="overflow-hidden rounded-xl border border-border-subtle bg-surface-elevated"
      >
        <div v-if="volumes.length === 0" class="p-8 text-center text-xs text-zinc-500">
          {{ t("storage", "noVolumes") }}
        </div>
        <div v-else class="divide-y divide-border-subtle">
          <div
            v-for="vol in volumes"
            :key="vol.name"
            class="flex items-center justify-between gap-4 px-4 py-3 hover:bg-zinc-900/60"
          >
            <div class="min-w-0">
              <div class="truncate font-mono text-xs font-medium text-zinc-100">
                {{ vol.name }}
              </div>
              <div class="mt-0.5 truncate font-mono text-[11px] text-zinc-500">
                {{ vol.driver }} • {{ vol.mountpoint }}
              </div>
            </div>
            <button
              type="button"
              title="Remove volume"
              :disabled="pendingAction?.target === `volume:${vol.name}`"
              class="rounded-md p-1.5 text-zinc-400 transition hover:bg-red-500/15 hover:text-red-400 disabled:opacity-40"
              @click="requestDeleteVolume(vol)"
            >
              <Loader2
                v-if="pendingAction?.target === `volume:${vol.name}`"
                class="h-4 w-4 animate-spin"
              />
              <Trash2 v-else class="h-4 w-4" />
            </button>
          </div>
        </div>
      </section>
    </div>

    <ConfirmDialog
      :open="Boolean(confirmState)"
      :title="confirmState?.title ?? ''"
      :description="confirmState?.description ?? ''"
      :confirm-label="confirmState?.confirmLabel ?? 'Confirm'"
      variant="danger"
      :loading="isConfirmLoading"
      @confirm="handleConfirm"
      @cancel="confirmState = null"
    />
  </div>
</template>
