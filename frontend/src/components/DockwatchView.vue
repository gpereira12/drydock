<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { Activity, ExternalLink, FolderPlus, GitBranch, RefreshCw, Smartphone, Square, Trash2 } from "lucide-vue-next";
import ConfirmDialog from "./ConfirmDialog.vue";
import type { DockwatchSnapshot } from "../../bindings/drydock/internal/domain/models.js";

type SubTab = "ports" | "emulators" | "worktrees";

const props = defineProps<{
  snapshot: DockwatchSnapshot | null;
  loading?: boolean;
  dockwatchEnabled: boolean;
  worktreesEnabled: boolean;
  pendingTarget?: string | null;
}>();

const emit = defineEmits<{
  (e: "refresh"): void;
  (e: "open-url", port: number): void;
  (e: "kill-process", pid: number): void;
  (e: "stop-emulator", platform: string, id: string): void;
  (e: "remove-worktree", repoRoot: string, path: string): void;
  (e: "add-folder"): void;
}>();

const subTab = ref<SubTab>(props.dockwatchEnabled ? "ports" : "worktrees");
const selectedUniverse = ref<string>("all");
const confirmState = ref<{ title: string; description: string; confirmLabel: string; onConfirm: () => void } | null>(null);

watch(
  () => [props.dockwatchEnabled, props.worktreesEnabled],
  ([dw, wt]) => {
    if (!dw && subTab.value !== "worktrees" && wt) subTab.value = "worktrees";
    if (!wt && subTab.value === "worktrees" && dw) subTab.value = "ports";
  }
);

const universes = computed(() => {
  const set = new Set<string>();
  for (const p of props.snapshot?.processes ?? []) if (p.universe) set.add(p.universe);
  for (const w of props.snapshot?.worktrees ?? []) if (w.universe) set.add(w.universe);
  return Array.from(set).sort();
});

watch(universes, (list) => {
  if (selectedUniverse.value !== "all" && !list.includes(selectedUniverse.value)) {
    selectedUniverse.value = "all";
  }
});

const processes = computed(() => {
  const list = props.snapshot?.processes ?? [];
  return selectedUniverse.value === "all" ? list : list.filter((p) => p.universe === selectedUniverse.value);
});
const emulators = computed(() => props.snapshot?.emulators ?? []);
const worktrees = computed(() => {
  const list = props.snapshot?.worktrees ?? [];
  return selectedUniverse.value === "all" ? list : list.filter((w) => w.universe === selectedUniverse.value);
});

function openConfirm(title: string, description: string, confirmLabel: string, action: () => void) {
  confirmState.value = { title, description, confirmLabel, onConfirm: () => { action(); confirmState.value = null; } };
}
</script>

<template>
  <div class="flex h-full flex-col overflow-hidden bg-surface">
    <header class="flex flex-wrap items-center justify-between gap-3 border-b border-border-subtle px-6 py-4">
      <div>
        <h1 class="text-base font-semibold text-zinc-100">Dockwatch</h1>
        <p class="text-xs text-zinc-500">Local ports, dev servers, emulators, and Git worktrees</p>
      </div>
      <div class="flex items-center gap-2">
        <div class="flex rounded-lg border border-border-subtle bg-surface-elevated p-0.5 text-xs">
          <button
            v-for="tab in ([
              { id: 'ports', label: `Ports & Servers (${processes.length})`, icon: Activity },
              { id: 'emulators', label: `Emulators (${emulators.length})`, icon: Smartphone },
              { id: 'worktrees', label: `Worktrees (${worktrees.length})`, icon: GitBranch },
            ] as const)"
            :key="tab.id"
            type="button"
            class="flex items-center gap-1.5 rounded-md px-2.5 py-1.5 font-medium transition"
            :class="subTab === tab.id ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-400 hover:text-zinc-200'"
            @click="subTab = tab.id"
          >
            <component :is="tab.icon" class="h-3.5 w-3.5" />
            {{ tab.label }}
          </button>
        </div>
        <button
          v-if="subTab === 'worktrees' && worktreesEnabled"
          type="button"
          class="flex items-center gap-1.5 rounded-lg border border-sky-500/30 bg-sky-500/15 px-2.5 py-1.5 text-xs font-medium text-sky-300 hover:bg-sky-500/25"
          @click="emit('add-folder')"
        >
          <FolderPlus class="h-3.5 w-3.5" />
          Add Folder
        </button>
        <button
          type="button"
          :disabled="loading"
          class="flex items-center gap-1.5 rounded-lg border border-border-subtle bg-surface-elevated px-2.5 py-1.5 text-xs text-zinc-300 hover:bg-zinc-800 disabled:opacity-50"
          @click="emit('refresh')"
        >
          <RefreshCw class="h-3.5 w-3.5" :class="loading ? 'animate-spin text-sky-400' : ''" />
          Refresh
        </button>
      </div>
    </header>

    <!-- Universe filter bar -->
    <div v-if="universes.length > 0" class="flex items-center gap-1.5 border-b border-border-subtle bg-surface-elevated/50 px-6 py-2">
      <span class="mr-1 text-[11px] font-medium text-zinc-500">Universe:</span>
      <button
        type="button"
        class="rounded-full px-2.5 py-0.5 text-[11px] font-medium transition"
        :class="selectedUniverse === 'all' ? 'bg-sky-500/20 text-sky-300 ring-1 ring-sky-500/40' : 'bg-surface-panel text-zinc-400 hover:text-zinc-200'"
        @click="selectedUniverse = 'all'"
      >All</button>
      <button
        v-for="u in universes"
        :key="u"
        type="button"
        class="rounded-full px-2.5 py-0.5 text-[11px] font-medium transition"
        :class="selectedUniverse === u ? 'bg-sky-500/20 text-sky-300 ring-1 ring-sky-500/40' : 'bg-surface-panel text-zinc-400 hover:text-zinc-200'"
        @click="selectedUniverse = u"
      >{{ u }}</button>
    </div>

    <div class="flex-1 overflow-y-auto p-6">
      <!-- Ports & Servers -->
      <div v-if="subTab === 'ports'" class="overflow-hidden rounded-xl border border-border-subtle bg-surface-elevated">
        <div v-if="!dockwatchEnabled" class="p-8 text-center text-xs text-zinc-500">
          Enable the Dockwatch extension in Settings → Extensions to inspect local ports and servers.
        </div>
        <div v-else-if="processes.length === 0" class="p-8 text-center text-xs text-zinc-500">
          No listening local TCP servers detected.
        </div>
        <table v-else class="w-full text-left text-xs">
          <thead class="border-b border-border-subtle bg-surface-panel text-[11px] text-zinc-400">
            <tr>
              <th class="px-4 py-2.5 font-medium">Port</th>
              <th class="px-4 py-2.5 font-medium">Name</th>
              <th class="px-4 py-2.5 font-medium">PID</th>
              <th class="px-4 py-2.5 font-medium">RAM</th>
              <th class="px-4 py-2.5 font-medium">Project Dir</th>
              <th class="px-4 py-2.5 font-medium">Universe</th>
              <th class="px-4 py-2.5 text-right font-medium">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border-subtle">
            <tr v-for="p in processes" :key="`${p.pid}-${p.port}`" class="hover:bg-zinc-900/60">
              <td class="px-4 py-2.5 font-mono font-semibold text-sky-300">:{{ p.port }}</td>
              <td class="px-4 py-2.5 font-medium text-zinc-100">{{ p.name }}</td>
              <td class="px-4 py-2.5 font-mono text-zinc-400">{{ p.pid }}</td>
              <td class="px-4 py-2.5 font-mono text-zinc-400">{{ p.memoryMb.toFixed(0) }} MB</td>
              <td class="max-w-xs truncate px-4 py-2.5 font-mono text-[11px] text-zinc-400" :title="p.workingDir">{{ p.workingDir || "—" }}</td>
              <td class="px-4 py-2.5">
                <span v-if="p.universe" class="rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-medium text-sky-300">{{ p.universe }}</span>
                <span v-else class="text-zinc-500">—</span>
              </td>
              <td class="px-4 py-2.5 text-right">
                <div class="inline-flex items-center gap-1.5">
                  <button type="button" title="Open in Browser" class="rounded-md p-1 text-zinc-400 hover:bg-zinc-800 hover:text-sky-300" @click="emit('open-url', p.port)">
                    <ExternalLink class="h-3.5 w-3.5" />
                  </button>
                  <button type="button" :disabled="pendingTarget === `pid:${p.pid}`" class="inline-flex items-center gap-1 rounded-md bg-red-500/15 px-2 py-1 text-[11px] font-medium text-red-300 hover:bg-red-500/25 disabled:opacity-50" @click="openConfirm(`Stop process ${p.name}?`, `Sends a termination signal to PID ${p.pid} on port ${p.port}.`, 'Stop Process', () => emit('kill-process', p.pid))">
                    <Square class="h-3 w-3" /> Stop
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Emulators -->
      <div v-else-if="subTab === 'emulators'" class="overflow-hidden rounded-xl border border-border-subtle bg-surface-elevated">
        <div v-if="!dockwatchEnabled" class="p-8 text-center text-xs text-zinc-500">
          Enable the Dockwatch extension in Settings → Extensions to inspect emulators.
        </div>
        <div v-else-if="emulators.length === 0" class="p-8 text-center text-xs text-zinc-500">
          No running Android emulators or iOS simulators detected.
        </div>
        <div v-else class="divide-y divide-border-subtle">
          <div v-for="emu in emulators" :key="`${emu.platform}-${emu.id}`" class="flex items-center justify-between px-4 py-3 text-xs">
            <div class="flex items-center gap-3">
              <span class="rounded-md bg-surface-panel px-2 py-0.5 font-mono text-[10px] uppercase text-zinc-300">{{ emu.platform }}</span>
              <div>
                <div class="font-medium text-zinc-100">{{ emu.name }}</div>
                <div class="font-mono text-[11px] text-zinc-500">{{ emu.id }}</div>
              </div>
            </div>
            <div class="flex items-center gap-3">
              <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-medium text-emerald-300">{{ emu.status }}</span>
              <button type="button" :disabled="pendingTarget === `emu:${emu.id}`" class="inline-flex items-center gap-1 rounded-md bg-red-500/15 px-2.5 py-1 text-[11px] font-medium text-red-300 hover:bg-red-500/25 disabled:opacity-50" @click="openConfirm(`Stop ${emu.platform.toUpperCase()} emulator?`, `Shut down ${emu.name} (${emu.id}) cleanly.`, 'Stop Emulator', () => emit('stop-emulator', emu.platform, emu.id))">
                <Square class="h-3 w-3" /> Stop
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Worktrees -->
      <div v-else class="overflow-hidden rounded-xl border border-border-subtle bg-surface-elevated">
        <div v-if="!worktreesEnabled" class="p-8 text-center text-xs text-zinc-500">
          Enable the Git Worktrees extension in Settings → Extensions to manage worktrees.
        </div>
        <div v-else-if="worktrees.length === 0" class="flex flex-col items-center gap-3 p-8 text-center text-xs text-zinc-500">
          <span>No Git worktrees found. Add a project folder to scan repositories and worktrees.</span>
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg border border-sky-500/30 bg-sky-500/15 px-3 py-1.5 text-xs font-medium text-sky-300 hover:bg-sky-500/25"
            @click="emit('add-folder')"
          >
            <FolderPlus class="h-3.5 w-3.5" /> Add Project Folder
          </button>
        </div>
        <div v-else class="divide-y divide-border-subtle">
          <div v-for="wt in worktrees" :key="wt.path" class="flex items-center justify-between gap-4 px-4 py-3 text-xs">
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="font-semibold text-zinc-100">{{ wt.branch || "(detached)" }}</span>
                <span v-if="wt.isMain" class="rounded-full bg-zinc-800 px-2 py-0.5 text-[10px] text-zinc-300">Main</span>
                <span v-if="wt.dirtyCount > 0" class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-medium text-amber-300">{{ wt.dirtyCount }} dirty</span>
                <span v-if="wt.universe" class="rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-medium text-sky-300">{{ wt.universe }}</span>
              </div>
              <div class="mt-0.5 truncate font-mono text-[11px] text-zinc-400" :title="wt.path">{{ wt.path }}</div>
            </div>
            <button
              type="button"
              :disabled="wt.isMain || pendingTarget === `wt:${wt.path}`"
              :title="wt.isMain ? 'Main worktree cannot be removed' : 'Remove secondary worktree'"
              class="inline-flex shrink-0 items-center gap-1 rounded-md bg-red-500/15 px-2.5 py-1 text-[11px] font-medium text-red-300 hover:bg-red-500/25 disabled:cursor-not-allowed disabled:opacity-40"
              @click="openConfirm(`Remove worktree ${wt.branch}?`, `Deletes secondary Git worktree at ${wt.path}.`, 'Remove Worktree', () => emit('remove-worktree', wt.repoRoot, wt.path))"
            >
              <Trash2 class="h-3 w-3" /> Remove
            </button>
          </div>
        </div>
      </div>
    </div>

    <ConfirmDialog :open="Boolean(confirmState)" :title="confirmState?.title ?? ''" :description="confirmState?.description ?? ''" :confirm-label="confirmState?.confirmLabel ?? 'Confirm'" variant="danger" @confirm="confirmState?.onConfirm()" @cancel="confirmState = null" />
  </div>
</template>
