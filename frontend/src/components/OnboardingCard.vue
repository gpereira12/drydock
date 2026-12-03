<script setup lang="ts">
import { onMounted, ref } from "vue";
import { Sparkles, Copy, Check, Loader2, Terminal } from "lucide-vue-next";
import * as DrydockService from "../../bindings/drydock/internal/services/drydockservice.js";
import type { OnboardingStatus } from "../../bindings/drydock/internal/domain/models.js";

const status = ref<OnboardingStatus | null>(null);
const running = ref(false);
const output = ref("");
const error = ref<string | null>(null);
const copied = ref(false);

onMounted(async () => {
  try {
    status.value = await DrydockService.CheckOnboarding();
  } catch {
    status.value = null;
  }
});

async function runSetup() {
  running.value = true;
  error.value = null;
  output.value = "";
  try {
    output.value = await DrydockService.RunOneClickSetup();
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err);
  } finally {
    running.value = false;
  }
}

async function copyCmd() {
  if (!status.value?.recommendedCmd) return;
  await navigator.clipboard.writeText(status.value.recommendedCmd);
  copied.value = true;
  setTimeout(() => (copied.value = false), 1500);
}
</script>

<template>
  <div class="mx-auto max-w-lg rounded-2xl border border-border-subtle bg-surface-elevated p-6 text-left shadow-xl">
    <div class="flex items-center gap-2.5">
      <div class="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
        <Sparkles class="h-4 w-4" />
      </div>
      <div>
        <h2 class="text-sm font-semibold text-zinc-100">Container Runtime Not Running</h2>
        <p class="text-xs text-zinc-500">
          Drydock detected <span class="font-mono text-zinc-300">{{ status?.os || "your OS" }}</span>. Start or install a runtime below.
        </p>
      </div>
    </div>

    <div v-if="status" class="mt-4 flex flex-wrap gap-1.5 text-[11px]">
      <span class="rounded-md px-2 py-0.5 font-mono" :class="status.hasDockerCli ? 'bg-emerald-500/15 text-emerald-300' : 'bg-zinc-800 text-zinc-500'">
        docker {{ status.hasDockerCli ? "✓" : "✗" }}
      </span>
      <span class="rounded-md px-2 py-0.5 font-mono" :class="status.hasColima ? 'bg-emerald-500/15 text-emerald-300' : 'bg-zinc-800 text-zinc-500'">
        colima {{ status.hasColima ? "✓" : "✗" }}
      </span>
      <span class="rounded-md px-2 py-0.5 font-mono" :class="status.hasPodman ? 'bg-emerald-500/15 text-emerald-300' : 'bg-zinc-800 text-zinc-500'">
        podman {{ status.hasPodman ? "✓" : "✗" }}
      </span>
    </div>

    <div v-if="status?.recommendedCmd" class="mt-4 flex items-center justify-between gap-2 rounded-lg border border-border-subtle bg-surface px-3 py-2 font-mono text-xs text-sky-300">
      <span class="flex items-center gap-2 truncate">
        <Terminal class="h-3.5 w-3.5 shrink-0 text-zinc-500" />
        <span class="truncate">{{ status.recommendedCmd }}</span>
      </span>
      <button type="button" class="shrink-0 rounded p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100" @click="copyCmd">
        <Check v-if="copied" class="h-3.5 w-3.5 text-emerald-400" />
        <Copy v-else class="h-3.5 w-3.5" />
      </button>
    </div>

    <div v-if="status?.canOneClick" class="mt-4">
      <button
        type="button"
        :disabled="running"
        class="flex w-full items-center justify-center gap-2 rounded-lg bg-sky-500/20 px-4 py-2 text-xs font-medium text-sky-200 ring-1 ring-sky-500/40 transition hover:bg-sky-500/30 disabled:opacity-50"
        @click="runSetup"
      >
        <Loader2 v-if="running" class="h-3.5 w-3.5 animate-spin" />
        <Sparkles v-else class="h-3.5 w-3.5" />
        {{ running ? "Setting up Colima..." : "1-Click Setup & Start Colima" }}
      </button>
    </div>

    <div v-if="error" class="mt-3 rounded-lg border border-red-500/30 bg-red-500/10 p-2.5 text-xs text-red-300">
      {{ error }}
    </div>
    <pre v-if="output" class="mt-3 max-h-28 overflow-auto rounded-lg border border-border-subtle bg-surface p-2.5 font-mono text-[11px] text-zinc-400">{{ output }}</pre>
  </div>
</template>
