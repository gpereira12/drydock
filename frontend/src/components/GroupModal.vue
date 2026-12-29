<script setup lang="ts">
import { ref, watch } from "vue";
import { X, FolderPlus, Loader2 } from "lucide-vue-next";
import type {
  ContainerGroup,
  ContainerSummary,
} from "../../bindings/drydock/internal/domain/models.js";

const props = defineProps<{
  open: boolean;
  initialGroup: ContainerGroup | null;
  containers: ContainerSummary[];
  saving?: boolean;
}>();

const emit = defineEmits<{
  (e: "save", group: ContainerGroup): void;
  (e: "cancel"): void;
}>();

const name = ref("");
const patternsInput = ref("");
const rootDirsInput = ref("");
const selectedNames = ref<string[]>([]);
const mcpPolicy = ref<"read-write" | "read-only" | "deny">("read-write");

watch(
  () => [props.open, props.initialGroup] as const,
  ([isOpen, grp]) => {
    if (!isOpen) return;
    name.value = grp?.name ?? "";
    patternsInput.value = (grp?.matchPatterns ?? []).join(", ");
    rootDirsInput.value = (grp?.rootDirs ?? []).join(", ");
    selectedNames.value = [...(grp?.containerNames ?? [])];
    const p = grp?.mcpPolicy;
    mcpPolicy.value = p === "read-only" || p === "deny" ? p : "read-write";
  },
  { immediate: true }
);

function toggleContainer(containerName: string) {
  const idx = selectedNames.value.indexOf(containerName);
  if (idx >= 0) {
    selectedNames.value.splice(idx, 1);
  } else {
    selectedNames.value.push(containerName);
  }
}

function submit() {
  if (props.saving) return;
  const trimmed = name.value.trim();
  if (!trimmed) return;
  const patterns = patternsInput.value
    .split(",")
    .map((p) => p.trim())
    .filter(Boolean);
  const rootDirs = rootDirsInput.value
    .split(",")
    .map((d) => d.trim())
    .filter(Boolean);

  emit("save", {
    id: props.initialGroup?.id ?? "",
    name: trimmed,
    matchPatterns: patterns,
    containerNames: selectedNames.value,
    rootDirs,
    mcpPolicy: mcpPolicy.value,
  });
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-xs"
    @click.self="!saving && emit('cancel')"
  >
    <div
      class="w-full max-w-lg rounded-xl border border-border-subtle bg-surface-elevated p-5 shadow-2xl"
    >
      <div class="flex items-center justify-between border-b border-border-subtle pb-3">
        <div class="flex items-center gap-2">
          <FolderPlus class="h-4 w-4 text-sky-400" />
          <h2 class="text-sm font-semibold text-zinc-100">
            {{ initialGroup ? "Edit Custom Group" : "New Custom Group" }}
          </h2>
        </div>
        <button
          type="button"
          class="rounded-md p-1 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200"
          @click="emit('cancel')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <form class="mt-4 space-y-4" @submit.prevent="submit">
        <div>
          <label class="block text-xs font-medium text-zinc-300">Group Name</label>
          <input
            v-model="name"
            type="text"
            required
            placeholder="e.g. Acme, Infra, Workers"
            class="mt-1.5 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-zinc-300">
            Auto-match Rules (comma-separated)
          </label>
          <p class="mt-0.5 text-[11px] text-zinc-500">
            Matches any container whose name, image, or stack contains these keywords.
          </p>
          <input
            v-model="patternsInput"
            type="text"
            placeholder="e.g. acme, broker, redis, nginx"
            class="mt-1.5 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-zinc-300">
            Project Root Folders (comma-separated)
          </label>
          <p class="mt-0.5 text-[11px] text-zinc-500">
            Optional local directories used by Dockwatch &amp; Worktrees to group servers and Git worktrees into this Universe.
          </p>
          <input
            v-model="rootDirsInput"
            type="text"
            placeholder="e.g. ~/Projects/acme-api, ~/Projects/acme-web"
            class="mt-1.5 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-zinc-300">
            MCP AI Agent Policy
          </label>
          <p class="mt-0.5 text-[11px] text-zinc-500">
            Controls what AI agents connected via <span class="font-mono">drydock mcp</span> can do with containers in this group.
          </p>
          <div class="mt-1.5 flex rounded-lg border border-border-subtle bg-surface p-0.5 text-xs">
            <button
              v-for="opt in ([
                { id: 'read-write', label: 'Read & Write' },
                { id: 'read-only', label: 'Read-Only' },
                { id: 'deny', label: 'Deny (Hidden)' },
              ] as const)"
              :key="opt.id"
              type="button"
              class="flex-1 rounded-md py-1.5 font-medium transition"
              :class="
                mcpPolicy === opt.id
                  ? opt.id === 'deny'
                    ? 'bg-red-500/20 text-red-300'
                    : opt.id === 'read-only'
                      ? 'bg-amber-500/20 text-amber-300'
                      : 'bg-sky-500/20 text-sky-300'
                  : 'text-zinc-400 hover:text-zinc-200'
              "
              @click="mcpPolicy = opt.id"
            >
              {{ opt.label }}
            </button>
          </div>
        </div>

        <div>
          <label class="block text-xs font-medium text-zinc-300">
            Pinned Containers ({{ selectedNames.length }} selected)
          </label>
          <div
            class="mt-1.5 max-h-44 overflow-y-auto rounded-lg border border-border-subtle bg-surface divide-y divide-border-subtle"
          >
            <label
              v-for="c in containers"
              :key="c.id"
              class="flex cursor-pointer items-center justify-between px-3 py-2 text-xs hover:bg-zinc-900"
            >
              <span class="flex items-center gap-2 truncate">
                <input
                  type="checkbox"
                  :checked="selectedNames.includes(c.name)"
                  class="rounded border-zinc-700 bg-zinc-900 text-sky-500"
                  @change="toggleContainer(c.name)"
                />
                <span class="truncate text-zinc-200">{{ c.name }}</span>
              </span>
              <span class="ml-2 shrink-0 font-mono text-[10px] text-zinc-500">
                {{ c.state }}
              </span>
            </label>
          </div>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            :disabled="saving"
            class="rounded-lg border border-border-subtle bg-surface-panel px-3 py-1.5 text-xs font-medium text-zinc-300 hover:bg-zinc-800 disabled:opacity-40"
            @click="emit('cancel')"
          >
            Cancel
          </button>
          <button
            type="submit"
            :disabled="saving"
            class="flex items-center gap-1.5 rounded-lg bg-sky-500/20 px-3.5 py-1.5 text-xs font-medium text-sky-200 ring-1 ring-sky-500/40 hover:bg-sky-500/30 disabled:opacity-60"
          >
            <Loader2 v-if="saving" class="h-3.5 w-3.5 animate-spin" />
            {{ saving ? "Saving..." : "Save Group" }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
