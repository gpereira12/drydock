<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { Search, Box, HardDrive, Hammer, Terminal, FileText, Cpu } from "lucide-vue-next";
import type { ContainerSummary } from "../../bindings/drydock/internal/domain/models.js";
import type { ActiveTab } from "../composables/useDrydock";
import type { DrawerTab } from "./ContainerDrawer.vue";

const props = defineProps<{
  open: boolean;
  containers: ContainerSummary[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "navigate", tab: ActiveTab): void;
  (e: "open-drawer", container: ContainerSummary, tab: DrawerTab): void;
  (e: "copy-mcp"): void;
}>();

const query = ref("");
const inputRef = ref<HTMLInputElement | null>(null);

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      query.value = "";
      setTimeout(() => inputRef.value?.focus(), 20);
    }
  }
);

function onKeyDown(e: KeyboardEvent) {
  if (e.key === "Escape" && props.open) {
    emit("close");
  }
}

onMounted(() => window.addEventListener("keydown", onKeyDown));
onUnmounted(() => window.removeEventListener("keydown", onKeyDown));

const matchedContainers = computed(() => {
  const q = query.value.trim().toLowerCase();
  const list = props.containers.filter((c) =>
    !q ? true : c.name.toLowerCase().includes(q) || c.image.toLowerCase().includes(q)
  );
  return list.slice(0, 8);
});
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-start justify-center bg-black/70 pt-20 p-4 backdrop-blur-xs"
    @click.self="emit('close')"
  >
    <div
      class="w-full max-w-lg overflow-hidden rounded-xl border border-border-subtle bg-surface-elevated shadow-2xl"
    >
      <div class="flex items-center gap-2.5 border-b border-border-subtle px-4 py-3">
        <Search class="h-4 w-4 text-zinc-500" />
        <input
          ref="inputRef"
          v-model="query"
          type="text"
          placeholder="Jump to view or container..."
          class="w-full bg-transparent text-sm text-zinc-100 placeholder-zinc-500 focus:outline-none"
        />
        <kbd class="rounded border border-border-subtle bg-surface px-1.5 py-0.5 font-mono text-[10px] text-zinc-500">
          ESC
        </kbd>
      </div>

      <div class="max-h-96 overflow-y-auto p-2 space-y-2">
        <!-- Quick Navigation -->
        <div>
          <div class="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-zinc-500">
            Navigation &amp; Actions
          </div>
          <button
            type="button"
            class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-xs text-zinc-200 hover:bg-zinc-800"
            @click="emit('navigate', 'containers'); emit('close')"
          >
            <Box class="h-3.5 w-3.5 text-sky-400" /> Go to Containers
          </button>
          <button
            type="button"
            class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-xs text-zinc-200 hover:bg-zinc-800"
            @click="emit('navigate', 'storage'); emit('close')"
          >
            <HardDrive class="h-3.5 w-3.5 text-sky-400" /> Go to Storage &amp; Maintenance
          </button>
          <button
            type="button"
            class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-xs text-zinc-200 hover:bg-zinc-800"
            @click="emit('navigate', 'builds'); emit('close')"
          >
            <Hammer class="h-3.5 w-3.5 text-sky-400" /> Go to Builds
          </button>
          <button
            type="button"
            class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-xs text-zinc-200 hover:bg-zinc-800"
            @click="emit('copy-mcp'); emit('close')"
          >
            <Cpu class="h-3.5 w-3.5 text-emerald-400" /> Copy MCP Config JSON
          </button>
        </div>

        <!-- Containers -->
        <div v-if="matchedContainers.length > 0">
          <div class="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-zinc-500">
            Containers
          </div>
          <div
            v-for="c in matchedContainers"
            :key="c.id"
            class="flex items-center justify-between rounded-lg px-2.5 py-2 text-xs hover:bg-zinc-800"
          >
            <div class="flex min-w-0 items-center gap-2">
              <span
                class="h-2 w-2 shrink-0 rounded-full"
                :class="c.state === 'running' ? 'bg-status-running' : 'bg-status-stopped'"
              />
              <span class="truncate text-zinc-200">{{ c.name }}</span>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <button
                type="button"
                class="flex items-center gap-1 rounded px-2 py-0.5 text-[11px] text-zinc-400 hover:bg-zinc-700 hover:text-zinc-100"
                @click="emit('open-drawer', c, 'logs'); emit('close')"
              >
                <FileText class="h-3 w-3" /> Logs
              </button>
              <button
                v-if="c.state === 'running'"
                type="button"
                class="flex items-center gap-1 rounded px-2 py-0.5 text-[11px] text-sky-300 hover:bg-sky-500/20"
                @click="emit('open-drawer', c, 'terminal'); emit('close')"
              >
                <Terminal class="h-3 w-3" /> Shell
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
