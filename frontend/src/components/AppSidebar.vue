<script setup lang="ts">
import { ref } from "vue";
import { Box, HardDrive, Hammer, Play, Square, RefreshCw, Cpu, Check, ArrowUpCircle } from "lucide-vue-next";
import DrydockLogo from "./DrydockLogo.vue";
import { useI18n, type Locale } from "../composables/useI18n";
import type { ActiveTab } from "../composables/useDrydock";
import type {
  DockerContextInfo,
  RuntimeStatus,
  UpdateInfo,
} from "../../bindings/drydock/internal/domain/models.js";

const props = defineProps<{
  activeTab: ActiveTab;
  runtime: RuntimeStatus | null;
  contexts: DockerContextInfo[];
  updateInfo: UpdateInfo | null;
  containerCount: number;
  runningCount: number;
  colimaBusy: boolean;
  refreshing: boolean;
  hasExternalChanges: boolean;
  getMcpConfig: () => Promise<string>;
}>();

const { locale, setLocale, t } = useI18n();
const copiedMcp = ref(false);

const locales: { id: Locale; label: string }[] = [
  { id: "en", label: "EN" },
  { id: "pt-BR", label: "PT" },
  { id: "es", label: "ES" },
];

async function copyMcpConfig() {
  const json = await props.getMcpConfig();
  await navigator.clipboard.writeText(json);
  copiedMcp.value = true;
  setTimeout(() => {
    copiedMcp.value = false;
  }, 2000);
}

const emit = defineEmits<{
  (e: "update:activeTab", tab: ActiveTab): void;
  (e: "toggle-colima", start: boolean): void;
  (e: "switch-context", host: string): void;
  (e: "open-palette"): void;
  (e: "open-update"): void;
  (e: "refresh"): void;
}>();

const navItems: { id: ActiveTab; labelKey: "containers" | "storage" | "builds"; icon: typeof Box }[] = [
  { id: "containers", labelKey: "containers", icon: Box },
  { id: "storage", labelKey: "storage", icon: HardDrive },
  { id: "builds", labelKey: "builds", icon: Hammer },
];
</script>

<template>
  <aside
    class="flex h-full w-64 shrink-0 flex-col justify-between border-r border-border-subtle bg-surface-elevated pt-10 pb-4 px-3 select-none"
  >
    <div>
      <!-- Brand -->
      <div class="mb-6 flex items-center justify-between px-2.5">
        <div class="flex items-center gap-2.5">
          <DrydockLogo :size="28" class="shrink-0" />
          <div>
            <div class="text-sm font-semibold tracking-tight text-zinc-100">Drydock</div>
            <div class="text-[11px] text-zinc-500">
              v{{ updateInfo?.currentVersion || "1.0.0" }} • Apache 2.0
            </div>
          </div>
        </div>
        <button
          type="button"
          :disabled="refreshing"
          :title="hasExternalChanges ? 'External changes detected — click to refresh' : t('nav', 'refresh')"
          class="relative rounded-md p-1.5 text-zinc-400 transition hover:bg-zinc-800 hover:text-zinc-200 disabled:opacity-60"
          @click="emit('refresh')"
        >
          <span
            v-if="hasExternalChanges && !refreshing"
            class="absolute -top-0.5 -right-0.5 flex h-2.5 w-2.5"
          >
            <span class="absolute inline-flex h-full w-full animate-ping rounded-full bg-sky-400 opacity-75" />
            <span class="relative inline-flex h-2.5 w-2.5 rounded-full bg-sky-400" />
          </span>
          <RefreshCw
            class="h-3.5 w-3.5"
            :class="refreshing ? 'animate-spin text-sky-400' : hasExternalChanges ? 'text-sky-300' : ''"
          />
        </button>
      </div>

      <!-- Navigation -->
      <nav class="space-y-1">
        <button
          v-for="item in navItems"
          :key="item.id"
          type="button"
          class="flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-xs font-medium transition"
          :class="
            activeTab === item.id
              ? 'bg-zinc-800/90 text-zinc-100 ring-1 ring-zinc-700/80'
              : 'text-zinc-400 hover:bg-zinc-800/40 hover:text-zinc-200'
          "
          @click="emit('update:activeTab', item.id)"
        >
          <span class="flex items-center gap-2.5">
            <component :is="item.icon" class="h-4 w-4" />
            {{ t("nav", item.labelKey) }}
          </span>
          <span
            v-if="item.id === 'containers'"
            class="rounded-md bg-zinc-900 px-1.5 py-0.5 text-[10px] font-mono text-zinc-400"
          >
            {{ runningCount }}/{{ containerCount }}
          </span>
        </button>
      </nav>
    </div>

    <!-- Footer: Update Badge + Quick Palette + MCP Config + Runtime Status -->
    <div class="space-y-2.5">
      <button
        v-if="updateInfo?.available"
        type="button"
        class="flex w-full items-center justify-between rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-xs font-medium text-emerald-300 transition hover:bg-emerald-500/20"
        @click="emit('open-update')"
      >
        <span class="flex items-center gap-2">
          <ArrowUpCircle class="h-3.5 w-3.5" />
          {{ t("nav", "updateAvailable", { version: updateInfo.latestVersion }) }}
        </span>
        <span class="text-[10px] text-emerald-400">{{ t("nav", "download") }}</span>
      </button>

      <!-- Language Selector (EN | PT | ES) -->
      <div class="flex rounded-lg border border-border-subtle bg-surface-panel p-0.5 text-[11px]">
        <button
          v-for="loc in locales"
          :key="loc.id"
          type="button"
          class="flex-1 rounded-md py-1 font-medium transition"
          :class="
            locale === loc.id
              ? 'bg-sky-500/20 text-sky-300'
              : 'text-zinc-400 hover:text-zinc-200'
          "
          @click="setLocale(loc.id)"
        >
          {{ loc.label }}
        </button>
      </div>

      <button
        type="button"
        class="flex w-full items-center justify-between rounded-lg border border-border-subtle bg-surface-panel px-3 py-1.5 text-xs text-zinc-400 transition hover:bg-zinc-800 hover:text-zinc-100"
        @click="emit('open-palette')"
      >
        <span>{{ t("nav", "commandPalette") }}</span>
        <kbd class="rounded border border-border-subtle bg-surface px-1.5 py-0.5 font-mono text-[10px] text-zinc-500">
          ⌘K
        </kbd>
      </button>

      <button
        type="button"
        class="flex w-full items-center justify-between rounded-lg border border-border-subtle bg-surface-panel px-3 py-2 text-xs font-medium text-zinc-300 transition hover:bg-zinc-800 hover:text-zinc-100"
        @click="copyMcpConfig"
      >
        <span class="flex items-center gap-2">
          <Check v-if="copiedMcp" class="h-3.5 w-3.5 text-emerald-400" />
          <Cpu v-else class="h-3.5 w-3.5 text-sky-400" />
          {{ copiedMcp ? t("nav", "mcpCopied") : t("nav", "copyMcp") }}
        </span>
        <span class="font-mono text-[10px] text-zinc-500">AI</span>
      </button>

      <div class="rounded-xl border border-border-subtle bg-surface-panel p-3">
      <div class="flex items-center justify-between">
        <div class="flex items-center gap-2">
          <span
            class="h-2 w-2 rounded-full"
            :class="runtime?.running ? 'bg-status-running shadow-[0_0_8px_#22c55e]' : 'bg-status-stopped'"
          />
          <span class="text-xs font-medium text-zinc-200">
            {{ runtime?.name || "Runtime" }}
          </span>
        </div>
        <span
          v-if="runtime?.dockerVersion"
          class="font-mono text-[10px] text-zinc-500"
        >
          v{{ runtime.dockerVersion }}
        </span>
      </div>

      <p class="mt-1.5 truncate text-[11px] text-zinc-500" :title="runtime?.socketPath">
        {{ runtime?.socketPath || "Detecting socket..." }}
      </p>

      <select
        v-if="contexts.length > 1"
        :value="contexts.find((c) => c.active)?.host || runtime?.socketPath"
        class="mt-2 w-full rounded-md border border-border-subtle bg-surface px-2 py-1 font-mono text-[11px] text-zinc-300 focus:border-sky-500/60 focus:outline-none"
        @change="emit('switch-context', ($event.target as HTMLSelectElement).value)"
      >
        <option v-for="ctx in contexts" :key="ctx.host" :value="ctx.host">
          {{ ctx.name }}
        </option>
      </select>

      <div v-if="runtime?.name === 'Colima'" class="mt-3">
        <button
          v-if="!runtime.running"
          type="button"
          :disabled="colimaBusy"
          class="flex w-full items-center justify-center gap-1.5 rounded-lg bg-sky-500/15 px-2.5 py-1.5 text-xs font-medium text-sky-300 ring-1 ring-sky-500/30 transition hover:bg-sky-500/25 disabled:opacity-50"
          @click="emit('toggle-colima', true)"
        >
          <Play class="h-3.5 w-3.5" />
          {{ colimaBusy ? "Starting Colima..." : "Start Colima" }}
        </button>
        <button
          v-else
          type="button"
          :disabled="colimaBusy"
          class="flex w-full items-center justify-center gap-1.5 rounded-lg bg-zinc-800 px-2.5 py-1.5 text-xs font-medium text-zinc-300 ring-1 ring-zinc-700 transition hover:bg-zinc-700 disabled:opacity-50"
          @click="emit('toggle-colima', false)"
        >
          <Square class="h-3.5 w-3.5" />
          {{ colimaBusy ? "Stopping..." : "Stop Colima" }}
        </button>
      </div>
    </div>
    </div>
  </aside>
</template>
