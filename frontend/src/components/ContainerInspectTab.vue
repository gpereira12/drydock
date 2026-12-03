<script setup lang="ts">
import { computed, ref, watch } from "vue";
import {
  Search,
  Copy,
  Check,
  Eye,
  EyeOff,
  HardDrive,
  FolderOpen,
  Network,
  KeyRound,
  Info,
} from "lucide-vue-next";
import type {
  ContainerInspect,
  ContainerSummary,
} from "../../bindings/drydock/internal/domain/models.js";

type InspectSubTab = "overview" | "mounts" | "env" | "networks";

const props = defineProps<{
  container: ContainerSummary;
  inspectData: ContainerInspect | null;
  loading: boolean;
}>();

const subTab = ref<InspectSubTab>("overview");
const query = ref("");
const revealSecrets = ref(false);
const copiedId = ref<string | null>(null);

watch(
  () => props.container.id,
  () => {
    query.value = "";
    revealSecrets.value = false;
  }
);

const normalizedQuery = computed(() => query.value.trim().toLowerCase());

const mounts = computed(() => props.inspectData?.mounts ?? []);
const envList = computed(() => props.inspectData?.env ?? []);
const networks = computed(() => props.inspectData?.networks ?? []);
const ports = computed(() => props.container.ports ?? []);

const filteredMounts = computed(() => {
  const q = normalizedQuery.value;
  if (!q) return mounts.value;
  return mounts.value.filter(
    (m) =>
      m.destination.toLowerCase().includes(q) ||
      m.source.toLowerCase().includes(q) ||
      (m.type || "").toLowerCase().includes(q)
  );
});

const filteredEnv = computed(() => {
  const q = normalizedQuery.value;
  if (!q) return envList.value;
  return envList.value.filter((entry) => entry.toLowerCase().includes(q));
});

const filteredNetworks = computed(() => {
  const q = normalizedQuery.value;
  if (!q) return networks.value;
  return networks.value.filter(
    (n) =>
      n.name.toLowerCase().includes(q) ||
      (n.ipAddress || "").toLowerCase().includes(q)
  );
});

function isSensitiveEnv(entry: string): boolean {
  const key = entry.split("=")[0]?.toUpperCase() ?? "";
  return /(SECRET|PASSWORD|PASS|TOKEN|KEY|AUTH|PRIVATE)/.test(key);
}

function formatEnv(entry: string): { key: string; value: string; masked: boolean } {
  const idx = entry.indexOf("=");
  if (idx < 0) return { key: entry, value: "", masked: false };
  const key = entry.slice(0, idx);
  const value = entry.slice(idx + 1);
  if (isSensitiveEnv(entry) && !revealSecrets.value) {
    return { key, value: "••••••••••••", masked: true };
  }
  return { key, value, masked: false };
}

function isVolumeMount(source: string, type?: string): boolean {
  if (type?.toLowerCase() === "volume") return true;
  return source.includes("/docker/volumes/");
}

async function copyText(id: string, text: string) {
  await navigator.clipboard.writeText(text);
  copiedId.value = id;
  setTimeout(() => {
    if (copiedId.value === id) copiedId.value = null;
  }, 1400);
}

async function copyAllEnv() {
  const lines = filteredEnv.value.map((entry) => {
    const f = formatEnv(entry);
    return f.value ? `${f.key}=${f.value}` : f.key;
  });
  await copyText("__all_env__", lines.join("\n"));
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <!-- Sticky Sub-tabs + Search -->
    <div class="shrink-0 space-y-2.5 border-b border-border-subtle bg-surface-elevated/60 px-5 py-3">
      <div class="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          class="flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition"
          :class="subTab === 'overview' ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200'"
          @click="subTab = 'overview'"
        >
          <Info class="h-3.5 w-3.5" /> Overview
        </button>
        <button
          type="button"
          class="flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition"
          :class="subTab === 'mounts' ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200'"
          @click="subTab = 'mounts'"
        >
          <FolderOpen class="h-3.5 w-3.5" /> Mounts
          <span class="rounded bg-zinc-800 px-1.5 py-0.2 font-mono text-[10px] text-zinc-400">{{ mounts.length }}</span>
        </button>
        <button
          type="button"
          class="flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition"
          :class="subTab === 'env' ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200'"
          @click="subTab = 'env'"
        >
          <KeyRound class="h-3.5 w-3.5" /> Env
          <span class="rounded bg-zinc-800 px-1.5 py-0.2 font-mono text-[10px] text-zinc-400">{{ envList.length }}</span>
        </button>
        <button
          type="button"
          class="flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition"
          :class="subTab === 'networks' ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200'"
          @click="subTab = 'networks'"
        >
          <Network class="h-3.5 w-3.5" /> Networks
          <span class="rounded bg-zinc-800 px-1.5 py-0.2 font-mono text-[10px] text-zinc-400">{{ networks.length }}</span>
        </button>
      </div>

      <div v-if="subTab !== 'overview'" class="flex items-center gap-2">
        <div class="relative flex-1">
          <Search class="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-zinc-500" />
          <input
            v-model="query"
            type="text"
            :placeholder="`Filter ${subTab}...`"
            class="w-full rounded-lg border border-border-subtle bg-surface py-1.5 pr-3 pl-8 text-xs text-zinc-200 placeholder:text-zinc-500 focus:border-sky-500/50 focus:outline-none"
          />
        </div>
        <template v-if="subTab === 'env'">
          <button
            type="button"
            class="flex shrink-0 items-center gap-1.5 rounded-lg border border-border-subtle bg-surface px-2.5 py-1.5 text-[11px] text-zinc-300 hover:bg-zinc-800"
            @click="revealSecrets = !revealSecrets"
          >
            <EyeOff v-if="revealSecrets" class="h-3.5 w-3.5" />
            <Eye v-else class="h-3.5 w-3.5" />
            {{ revealSecrets ? "Mask" : "Reveal" }}
          </button>
          <button
            type="button"
            class="flex shrink-0 items-center gap-1.5 rounded-lg border border-border-subtle bg-surface px-2.5 py-1.5 text-[11px] text-zinc-300 hover:bg-zinc-800"
            @click="copyAllEnv"
          >
            <Check v-if="copiedId === '__all_env__'" class="h-3.5 w-3.5 text-emerald-400" />
            <Copy v-else class="h-3.5 w-3.5" />
            Copy .env
          </button>
        </template>
      </div>
    </div>

    <!-- Body -->
    <div class="flex-1 overflow-y-auto p-5">
      <div v-if="loading" class="text-xs text-zinc-500">Loading inspection data...</div>
      <template v-else-if="inspectData">
        <!-- OVERVIEW -->
        <div v-if="subTab === 'overview'" class="space-y-4">
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div class="rounded-xl border border-border-subtle bg-surface-elevated p-3.5">
              <div class="text-[11px] font-medium text-zinc-500">Image</div>
              <div class="mt-1 flex items-center justify-between gap-2">
                <span class="truncate font-mono text-xs text-zinc-200" :title="inspectData.image || container.image">
                  {{ inspectData.image || container.image }}
                </span>
                <button type="button" class="shrink-0 rounded p-1 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200" @click="copyText('img', inspectData.image || container.image)">
                  <Check v-if="copiedId === 'img'" class="h-3.5 w-3.5 text-emerald-400" />
                  <Copy v-else class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
            <div class="rounded-xl border border-border-subtle bg-surface-elevated p-3.5">
              <div class="flex items-center justify-between">
                <span class="text-[11px] font-medium text-zinc-500">Container ID</span>
                <span
                  class="rounded px-1.5 py-0.5 font-mono text-[10px]"
                  :class="(inspectData.restartCount ?? 0) > 0 ? 'bg-amber-500/15 text-amber-300' : 'bg-zinc-800 text-zinc-400'"
                >
                  Restarts: {{ inspectData.restartCount ?? 0 }}
                </span>
              </div>
              <div class="mt-1 flex items-center justify-between gap-2">
                <span class="truncate font-mono text-xs text-zinc-200" :title="inspectData.id">{{ container.shortId }}</span>
                <button type="button" class="shrink-0 rounded p-1 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200" @click="copyText('cid', inspectData.id)">
                  <Check v-if="copiedId === 'cid'" class="h-3.5 w-3.5 text-emerald-400" />
                  <Copy v-else class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-border-subtle bg-surface-elevated p-4">
            <div class="text-xs font-semibold text-zinc-200">Published Ports ({{ ports.length }})</div>
            <div v-if="!ports.length" class="mt-2 text-xs text-zinc-500">No host ports published.</div>
            <div v-else class="mt-2.5 flex flex-wrap gap-2">
              <button
                v-for="p in ports"
                :key="p"
                type="button"
                class="flex items-center gap-1.5 rounded-lg border border-border-subtle bg-surface px-2.5 py-1 font-mono text-xs text-sky-300 hover:border-sky-500/40"
                @click="copyText(`port:${p}`, p)"
              >
                <span>{{ p }}</span>
                <Check v-if="copiedId === `port:${p}`" class="h-3 w-3 text-emerald-400" />
                <Copy v-else class="h-3 w-3 opacity-60" />
              </button>
            </div>
          </div>

          <div class="rounded-xl border border-border-subtle bg-surface-elevated p-4">
            <div class="text-xs font-semibold text-zinc-200">Networks ({{ networks.length }})</div>
            <div v-if="!networks.length" class="mt-2 text-xs text-zinc-500">No networks attached.</div>
            <div v-else class="mt-2.5 space-y-2">
              <div v-for="net in networks" :key="net.name" class="flex items-center justify-between rounded-lg border border-border-subtle bg-surface px-3 py-2 font-mono text-xs">
                <span class="text-zinc-200">{{ net.name }}</span>
                <button type="button" class="flex items-center gap-1.5 text-sky-300 hover:underline" @click="copyText(`ip:${net.name}`, net.ipAddress || '')">
                  <span>{{ net.ipAddress || "no IP" }}</span>
                  <Check v-if="copiedId === `ip:${net.name}`" class="h-3 w-3 text-emerald-400" />
                  <Copy v-else-if="net.ipAddress" class="h-3 w-3 opacity-60" />
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- MOUNTS -->
        <div v-else-if="subTab === 'mounts'" class="space-y-2">
          <div v-if="!filteredMounts.length" class="text-xs text-zinc-500">No matching mounts.</div>
          <div
            v-for="(m, idx) in filteredMounts"
            :key="`${m.destination}-${idx}`"
            class="group rounded-xl border border-border-subtle bg-surface-elevated p-3 transition hover:border-border-strong"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-2">
                <HardDrive v-if="isVolumeMount(m.source, m.type)" class="h-3.5 w-3.5 shrink-0 text-violet-400" />
                <FolderOpen v-else class="h-3.5 w-3.5 shrink-0 text-sky-400" />
                <span class="truncate font-mono text-xs font-medium text-zinc-100" :title="m.destination">{{ m.destination }}</span>
              </div>
              <div class="flex shrink-0 items-center gap-1.5">
                <span
                  class="rounded px-1.5 py-0.5 font-mono text-[10px]"
                  :class="isVolumeMount(m.source, m.type) ? 'bg-violet-500/15 text-violet-300' : 'bg-sky-500/15 text-sky-300'"
                >{{ isVolumeMount(m.source, m.type) ? "volume" : "bind" }}</span>
                <span
                  class="rounded px-1.5 py-0.5 font-mono text-[10px]"
                  :class="m.rw ? 'bg-emerald-500/15 text-emerald-300' : 'bg-amber-500/15 text-amber-300'"
                >{{ m.rw ? "rw" : "ro" }}</span>
                <button
                  type="button"
                  title="Copy host path"
                  class="rounded p-1 text-zinc-500 opacity-70 hover:bg-zinc-800 hover:text-zinc-200 group-hover:opacity-100"
                  @click="copyText(`m:${idx}`, m.source)"
                >
                  <Check v-if="copiedId === `m:${idx}`" class="h-3 w-3 text-emerald-400" />
                  <Copy v-else class="h-3 w-3" />
                </button>
              </div>
            </div>
            <div class="mt-1.5 truncate font-mono text-[11px] text-zinc-400" :title="m.source">
              {{ m.source }}
            </div>
          </div>
        </div>

        <!-- ENV -->
        <div v-else-if="subTab === 'env'" class="divide-y divide-border-subtle rounded-xl border border-border-subtle bg-surface-elevated">
          <div v-if="!filteredEnv.length" class="p-4 text-xs text-zinc-500">No matching environment variables.</div>
          <div
            v-for="entry in filteredEnv"
            :key="entry"
            class="flex items-center justify-between gap-2 px-3.5 py-2 font-mono text-[11px]"
          >
            <div class="min-w-0 truncate" :title="formatEnv(entry).masked ? `${formatEnv(entry).key} (masked)` : entry">
              <span class="text-sky-300">{{ formatEnv(entry).key }}</span>
              <span class="text-zinc-600">=</span>
              <span class="text-zinc-300">{{ formatEnv(entry).value }}</span>
            </div>
            <button
              type="button"
              title="Copy"
              class="shrink-0 rounded p-1 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200"
              @click="copyText(`env:${entry}`, entry)"
            >
              <Check v-if="copiedId === `env:${entry}`" class="h-3 w-3 text-emerald-400" />
              <Copy v-else class="h-3 w-3" />
            </button>
          </div>
        </div>

        <!-- NETWORKS -->
        <div v-else class="space-y-2">
          <div v-if="!filteredNetworks.length" class="text-xs text-zinc-500">No matching networks.</div>
          <div
            v-for="net in filteredNetworks"
            :key="net.name"
            class="flex items-center justify-between rounded-xl border border-border-subtle bg-surface-elevated px-4 py-3 font-mono text-xs"
          >
            <span class="font-medium text-zinc-200">{{ net.name }}</span>
            <button
              type="button"
              class="flex items-center gap-1.5 rounded-md border border-border-subtle bg-surface px-2.5 py-1 text-sky-300 hover:border-sky-500/40"
              @click="copyText(`net:${net.name}`, net.ipAddress || '')"
            >
              <span>{{ net.ipAddress || "no IP" }}</span>
              <Check v-if="copiedId === `net:${net.name}`" class="h-3 w-3 text-emerald-400" />
              <Copy v-else-if="net.ipAddress" class="h-3 w-3 opacity-60" />
            </button>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>
