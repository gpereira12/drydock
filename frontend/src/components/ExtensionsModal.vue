<script setup lang="ts">
import { onMounted, onUnmounted } from "vue";
import { Blocks, Loader2, X, Activity, GitBranch } from "lucide-vue-next";
import type { ExtensionInfo } from "../../bindings/drydock/internal/domain/models.js";

const props = defineProps<{
  open: boolean;
  extensions: ExtensionInfo[];
  busyId?: string | null;
}>();

const emit = defineEmits<{
  (e: "toggle", id: string, enabled: boolean): void;
  (e: "close"): void;
}>();

function onKeyDown(e: KeyboardEvent) {
  if (e.key === "Escape" && props.open) {
    emit("close");
  }
}

onMounted(() => window.addEventListener("keydown", onKeyDown));
onUnmounted(() => window.removeEventListener("keydown", onKeyDown));
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-xs"
    @click.self="emit('close')"
  >
    <div
      role="dialog"
      aria-modal="true"
      class="w-full max-w-lg rounded-xl border border-border-subtle bg-surface-elevated p-5 shadow-2xl"
    >
      <div class="flex items-center justify-between border-b border-border-subtle pb-3">
        <div class="flex items-center gap-2">
          <Blocks class="h-4 w-4 text-sky-400" />
          <div>
            <h2 class="text-sm font-semibold text-zinc-100">Extensions Catalog</h2>
            <p class="text-[11px] text-zinc-500">
              Opt-in tools for local runtime inspection. Disabled extensions load 0 bytes.
            </p>
          </div>
        </div>
        <button
          type="button"
          class="rounded-md p-1 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <div class="mt-4 space-y-2.5">
        <div
          v-for="ext in extensions"
          :key="ext.id"
          class="flex items-start justify-between gap-4 rounded-xl border border-border-subtle bg-surface p-3.5"
        >
          <div class="flex items-start gap-3 min-w-0">
            <div
              class="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-border-subtle bg-surface-panel"
            >
              <GitBranch v-if="ext.id === 'worktrees'" class="h-4 w-4 text-sky-400" />
              <Activity v-else class="h-4 w-4 text-emerald-400" />
            </div>
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="text-xs font-semibold text-zinc-100">{{ ext.name }}</span>
                <span
                  class="rounded-full px-2 py-0.5 text-[10px] font-medium"
                  :class="
                    ext.enabled
                      ? 'bg-emerald-500/15 text-emerald-300 ring-1 ring-emerald-500/30'
                      : 'bg-zinc-800 text-zinc-400'
                  "
                >
                  {{ ext.enabled ? "Enabled" : "Disabled" }}
                </span>
              </div>
              <p class="mt-1 text-[11px] leading-relaxed text-zinc-400">
                {{ ext.description }}
              </p>
            </div>
          </div>

          <button
            type="button"
            role="switch"
            :aria-checked="ext.enabled"
            :disabled="busyId === `ext:${ext.id}`"
            class="mt-0.5 flex shrink-0 items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition disabled:opacity-50"
            :class="
              ext.enabled
                ? 'border border-border-subtle bg-surface-panel text-zinc-300 hover:bg-zinc-800'
                : 'bg-sky-500/20 text-sky-200 ring-1 ring-sky-500/40 hover:bg-sky-500/30'
            "
            @click="emit('toggle', ext.id, !ext.enabled)"
          >
            <Loader2 v-if="busyId === `ext:${ext.id}`" class="h-3.5 w-3.5 animate-spin" />
            {{ ext.enabled ? "Disable" : "Enable" }}
          </button>
        </div>

        <p v-if="extensions.length === 0" class="py-6 text-center text-xs text-zinc-500">
          No extensions available.
        </p>
      </div>

      <div class="mt-4 flex justify-end border-t border-border-subtle pt-3">
        <button
          type="button"
          class="rounded-lg border border-border-subtle bg-surface-panel px-3.5 py-1.5 text-xs font-medium text-zinc-300 hover:bg-zinc-800"
          @click="emit('close')"
        >
          Done
        </button>
      </div>
    </div>
  </div>
</template>
