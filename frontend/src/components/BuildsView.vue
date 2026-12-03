<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "../composables/useI18n";
import {
  FolderOpen,
  Hammer,
  Loader2,
  Play,
  Square,
  CheckCircle2,
  XCircle,
  Ban,
} from "lucide-vue-next";
import type {
  BuildRecord,
  BuildRequest,
} from "../../bindings/drydock/internal/domain/models.js";

const props = defineProps<{
  builds: BuildRecord[];
  liveLogs: Record<string, string>;
  starting: boolean;
  pickDirectory: () => Promise<string>;
  startBuild: (req: BuildRequest) => Promise<BuildRecord | null>;
  cancelBuild: (id: string) => Promise<void>;
}>();

const { t } = useI18n();
const mode = ref<"dockerfile" | "compose">("dockerfile");
const contextDir = ref("");
const tag = ref("");
const file = ref("");
const noCache = ref(false);
const selectedBuildId = ref<string | null>(null);

const activeBuild = computed<BuildRecord | null>(() => {
  if (selectedBuildId.value) {
    const found = props.builds.find((b) => b.id === selectedBuildId.value);
    if (found) return found;
  }
  return props.builds[0] ?? null;
});

const activeOutput = computed(() => {
  if (!activeBuild.value) return "";
  const live = props.liveLogs[activeBuild.value.id];
  if (live !== undefined && live !== "") return live;
  return activeBuild.value.output || "";
});

async function browseFolder() {
  const dir = await props.pickDirectory();
  if (dir) {
    contextDir.value = dir;
  }
}

async function runBuild() {
  if (props.starting || !contextDir.value.trim()) return;
  const rec = await props.startBuild({
    mode: mode.value,
    contextDir: contextDir.value.trim(),
    tag: tag.value.trim(),
    file: file.value.trim(),
    service: "",
    noCache: noCache.value,
  });
  if (rec) {
    selectedBuildId.value = rec.id;
  }
}

function formatDuration(ms: number): string {
  if (!ms) return "—";
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}
</script>

<template>
  <div class="flex h-full flex-col">
    <header class="flex items-center justify-between border-b border-border-subtle px-6 py-4">
      <div>
        <h1 class="text-base font-semibold text-zinc-100">{{ t("builds", "title") }}</h1>
        <p class="text-xs text-zinc-500">
          {{ t("builds", "subtitle") }}
        </p>
      </div>
    </header>

    <div class="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto p-6">
      <!-- Build Form Card -->
      <section class="rounded-xl border border-border-subtle bg-surface-elevated p-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex rounded-lg border border-border-subtle bg-surface p-0.5 text-xs">
            <button
              type="button"
              class="rounded-md px-3 py-1 transition"
              :class="
                mode === 'dockerfile'
                  ? 'bg-sky-500/20 text-sky-300'
                  : 'text-zinc-400 hover:text-zinc-200'
              "
              @click="mode = 'dockerfile'"
            >
              Dockerfile
            </button>
            <button
              type="button"
              class="rounded-md px-3 py-1 transition"
              :class="
                mode === 'compose'
                  ? 'bg-sky-500/20 text-sky-300'
                  : 'text-zinc-400 hover:text-zinc-200'
              "
              @click="mode = 'compose'"
            >
              Docker Compose
            </button>
          </div>

          <label
            v-if="mode === 'dockerfile'"
            class="flex cursor-pointer items-center gap-2 text-xs text-zinc-400"
          >
            <input
              v-model="noCache"
              type="checkbox"
              class="rounded border-zinc-700 bg-zinc-900 text-sky-500"
            />
            Disable build cache (--no-cache)
          </label>
        </div>

        <div class="mt-4 grid grid-cols-1 gap-3 md:grid-cols-12">
          <div class="md:col-span-6">
            <label class="block text-xs font-medium text-zinc-300">Project Directory *</label>
            <div class="mt-1.5 flex gap-2">
              <input
                v-model="contextDir"
                type="text"
                placeholder="/path/to/your/project"
                class="w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
              />
              <button
                type="button"
                class="flex shrink-0 items-center gap-1.5 rounded-lg border border-border-subtle bg-surface-panel px-3 py-2 text-xs font-medium text-zinc-300 hover:bg-zinc-800"
                @click="browseFolder"
              >
                <FolderOpen class="h-3.5 w-3.5 text-sky-400" />
                Browse
              </button>
            </div>
          </div>

          <div v-if="mode === 'dockerfile'" class="md:col-span-3">
            <label class="block text-xs font-medium text-zinc-300">Image Tag</label>
            <input
              v-model="tag"
              type="text"
              placeholder="my-app:local"
              class="mt-1.5 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
            />
          </div>

          <div :class="mode === 'dockerfile' ? 'md:col-span-3' : 'md:col-span-6'">
            <label class="block text-xs font-medium text-zinc-300">
              {{ mode === "dockerfile" ? "Dockerfile (optional)" : "Compose File (optional)" }}
            </label>
            <input
              v-model="file"
              type="text"
              :placeholder="mode === 'dockerfile' ? 'Dockerfile' : 'docker-compose.yml'"
              class="mt-1.5 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
            />
          </div>
        </div>

        <div class="mt-4 flex items-center justify-end gap-2">
          <button
            type="button"
            :disabled="starting || !contextDir.trim()"
            class="flex items-center gap-1.5 rounded-lg bg-sky-500/20 px-4 py-2 text-xs font-medium text-sky-200 ring-1 ring-sky-500/40 transition hover:bg-sky-500/30 disabled:opacity-50"
            @click="runBuild"
          >
            <Loader2 v-if="starting" class="h-3.5 w-3.5 animate-spin" />
            <Play v-else class="h-3.5 w-3.5" />
            {{
              starting
                ? "Starting..."
                : mode === "dockerfile"
                  ? "Build Image"
                  : "Compose Up --build"
            }}
          </button>
        </div>
      </section>

      <!-- Live Output + History -->
      <div class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-12">
        <!-- History Sidebar -->
        <section
          class="flex flex-col overflow-hidden rounded-xl border border-border-subtle bg-surface-elevated lg:col-span-4"
        >
          <div class="border-b border-border-subtle px-4 py-2.5 text-xs font-semibold text-zinc-300">
            Recent Builds ({{ builds.length }})
          </div>
          <div v-if="builds.length === 0" class="flex flex-1 items-center justify-center p-6 text-center text-xs text-zinc-500">
            No builds run in this session yet.
          </div>
          <div v-else class="flex-1 divide-y divide-border-subtle overflow-y-auto">
            <button
              v-for="b in builds"
              :key="b.id"
              type="button"
              class="flex w-full items-center justify-between gap-2 px-4 py-3 text-left transition hover:bg-zinc-900/60"
              :class="activeBuild?.id === b.id ? 'bg-zinc-900/90' : ''"
              @click="selectedBuildId = b.id"
            >
              <div class="min-w-0">
                <div class="flex items-center gap-1.5 text-xs font-medium text-zinc-200">
                  <Loader2 v-if="b.status === 'running'" class="h-3.5 w-3.5 animate-spin text-sky-400" />
                  <CheckCircle2 v-else-if="b.status === 'success'" class="h-3.5 w-3.5 text-emerald-400" />
                  <Ban v-else-if="b.status === 'cancelled'" class="h-3.5 w-3.5 text-amber-400" />
                  <XCircle v-else class="h-3.5 w-3.5 text-red-400" />
                  <span class="truncate">{{ b.tag || b.mode }}</span>
                </div>
                <div class="mt-0.5 truncate font-mono text-[10px] text-zinc-500">
                  {{ b.contextDir }}
                </div>
              </div>
              <span class="shrink-0 font-mono text-[10px] text-zinc-500">
                {{ b.status === "running" ? "running" : formatDuration(b.durationMs) }}
              </span>
            </button>
          </div>
        </section>

        <!-- Output Terminal -->
        <section
          class="flex min-h-[260px] flex-col overflow-hidden rounded-xl border border-border-subtle bg-surface lg:col-span-8"
        >
          <div class="flex items-center justify-between border-b border-border-subtle bg-surface-elevated px-4 py-2.5">
            <div class="flex items-center gap-2 text-xs font-medium text-zinc-300">
              <Hammer class="h-3.5 w-3.5 text-sky-400" />
              <span>{{ activeBuild ? activeBuild.tag || activeBuild.mode : "Build Output" }}</span>
            </div>
            <button
              v-if="activeBuild?.status === 'running'"
              type="button"
              class="flex items-center gap-1 rounded-md bg-red-500/15 px-2.5 py-1 text-[11px] font-medium text-red-300 ring-1 ring-red-500/30 hover:bg-red-500/25"
              @click="cancelBuild(activeBuild.id)"
            >
              <Square class="h-3 w-3" />
              Cancel Build
            </button>
          </div>
          <pre
            class="flex-1 overflow-auto p-4 font-mono text-xs leading-relaxed whitespace-pre-wrap text-zinc-300"
          >{{ activeOutput || "Select a project directory and click Build to see live output here." }}</pre>
        </section>
      </div>
    </div>
  </div>
</template>
