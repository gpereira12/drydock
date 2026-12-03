<script setup lang="ts">
import { ref, watch } from "vue";
import { X, Server, Trash2, Loader2 } from "lucide-vue-next";
import type { DockerContextInfo } from "../../bindings/drydock/internal/domain/models.js";

const props = defineProps<{
  open: boolean;
  contexts: DockerContextInfo[];
  saving?: boolean;
  error?: string | null;
}>();

const emit = defineEmits<{
  (e: "save", name: string, host: string, remoteSocket: string): void;
  (e: "delete", host: string): void;
  (e: "cancel"): void;
}>();

const name = ref("");
const host = ref("ssh://");
const remoteSocket = ref("/var/run/docker.sock");

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) return;
    name.value = "";
    host.value = "ssh://";
    remoteSocket.value = "/var/run/docker.sock";
  }
);

function submit() {
  if (props.saving) return;
  if (!host.value.trim()) return;
  emit("save", name.value.trim(), host.value.trim(), remoteSocket.value.trim());
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-xs"
    @click.self="!saving && emit('cancel')"
  >
    <div class="w-full max-w-md rounded-xl border border-border-subtle bg-surface-elevated p-5 shadow-2xl">
      <div class="flex items-center justify-between border-b border-border-subtle pb-3">
        <div class="flex items-center gap-2">
          <Server class="h-4 w-4 text-sky-400" />
          <h2 class="text-sm font-semibold text-zinc-100">SSH Remote Docker Hosts</h2>
        </div>
        <button
          type="button"
          class="rounded-md p-1 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200"
          @click="emit('cancel')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <form class="mt-4 space-y-3" @submit.prevent="submit">
        <div>
          <label class="block text-xs font-medium text-zinc-300">Label (optional)</label>
          <input
            v-model="name"
            type="text"
            placeholder="e.g. prod-eu, mac-mini"
            class="mt-1 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-zinc-300">SSH URI *</label>
          <input
            v-model="host"
            type="text"
            required
            placeholder="ssh://ubuntu@192.168.1.20:22"
            class="mt-1 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-zinc-300">Remote Socket Path</label>
          <input
            v-model="remoteSocket"
            type="text"
            placeholder="/var/run/docker.sock"
            class="mt-1 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
          />
          <p class="mt-1 text-[10px] text-zinc-500">
            Supports rootless Docker, Podman, or remote Colima sockets. Binds strictly to 127.0.0.1.
          </p>
        </div>

        <div v-if="error" class="rounded-lg border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-300">
          {{ error }}
        </div>

        <div class="flex justify-end gap-2 pt-1">
          <button
            type="button"
            class="rounded-lg border border-border-subtle px-3 py-1.5 text-xs text-zinc-300 hover:bg-zinc-800"
            @click="emit('cancel')"
          >
            Close
          </button>
          <button
            type="submit"
            :disabled="saving"
            class="flex items-center gap-1.5 rounded-lg bg-sky-500/20 px-3 py-1.5 text-xs font-medium text-sky-200 ring-1 ring-sky-500/40 hover:bg-sky-500/30 disabled:opacity-50"
          >
            <Loader2 v-if="saving" class="h-3.5 w-3.5 animate-spin" />
            Save Host
          </button>
        </div>
      </form>

      <div
        v-if="contexts.some((c) => c.host.startsWith('ssh://'))"
        class="mt-4 border-t border-border-subtle pt-3"
      >
        <div class="mb-2 text-[10px] font-semibold uppercase tracking-wider text-zinc-500">
          Saved SSH Hosts
        </div>
        <div class="space-y-1.5">
          <div
            v-for="ctx in contexts.filter((c) => c.host.startsWith('ssh://'))"
            :key="ctx.host"
            class="flex items-center justify-between rounded-lg border border-border-subtle bg-surface px-3 py-2 text-xs"
          >
            <div class="min-w-0">
              <div class="truncate font-medium text-zinc-200">{{ ctx.name }}</div>
              <div class="truncate font-mono text-[10px] text-zinc-500">{{ ctx.host }}</div>
            </div>
            <button
              type="button"
              title="Remove SSH host"
              class="rounded p-1 text-zinc-500 hover:bg-red-500/15 hover:text-red-400"
              @click="emit('delete', ctx.host)"
            >
              <Trash2 class="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
