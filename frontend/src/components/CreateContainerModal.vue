<script setup lang="ts">
import { ref, watch } from "vue";
import { Box, Loader2, Plus, Trash2, X } from "lucide-vue-next";
import type {
  CreateContainerRequest,
  PortMapping,
} from "../../bindings/drydock/internal/domain/models.js";

const props = defineProps<{
  open: boolean;
  creating: boolean;
}>();

const emit = defineEmits<{
  (e: "create", req: CreateContainerRequest): void;
  (e: "cancel"): void;
}>();

const image = ref("");
const name = ref("");
const autoStart = ref(true);
const ports = ref<PortMapping[]>([{ hostPort: "", containerPort: "", protocol: "tcp" }]);
const envVars = ref<string[]>([""]);

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) return;
    image.value = "";
    name.value = "";
    autoStart.value = true;
    ports.value = [{ hostPort: "", containerPort: "", protocol: "tcp" }];
    envVars.value = [""];
  }
);

function addPort() {
  ports.value.push({ hostPort: "", containerPort: "", protocol: "tcp" });
}

function removePort(idx: number) {
  ports.value.splice(idx, 1);
}

function addEnv() {
  envVars.value.push("");
}

function removeEnv(idx: number) {
  envVars.value.splice(idx, 1);
}

function submit() {
  if (props.creating) return;
  const trimmedImage = image.value.trim();
  if (!trimmedImage) return;

  const validPorts = ports.value
    .filter((p) => p.containerPort.trim() !== "")
    .map((p) => ({
      hostPort: p.hostPort.trim(),
      containerPort: p.containerPort.trim(),
      protocol: p.protocol || "tcp",
    }));

  const validEnv = envVars.value.map((e) => e.trim()).filter(Boolean);

  emit("create", {
    image: trimmedImage,
    name: name.value.trim(),
    ports: validPorts,
    env: validEnv,
    autoStart: autoStart.value,
  });
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-xs"
    @click.self="!creating && emit('cancel')"
  >
    <div
      class="w-full max-w-lg rounded-xl border border-border-subtle bg-surface-elevated p-5 shadow-2xl"
    >
      <div class="flex items-center justify-between border-b border-border-subtle pb-3">
        <div class="flex items-center gap-2">
          <Box class="h-4 w-4 text-sky-400" />
          <h2 class="text-sm font-semibold text-zinc-100">New Container</h2>
        </div>
        <button
          type="button"
          :disabled="creating"
          class="rounded-md p-1 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200 disabled:opacity-40"
          @click="emit('cancel')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <form class="mt-4 space-y-4" @submit.prevent="submit">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="block text-xs font-medium text-zinc-300">Image *</label>
            <input
              v-model="image"
              type="text"
              required
              placeholder="e.g. redis:7-alpine, nginx:latest"
              class="mt-1.5 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
            />
          </div>
          <div>
            <label class="block text-xs font-medium text-zinc-300">Container Name</label>
            <input
              v-model="name"
              type="text"
              placeholder="Optional (auto-generated)"
              class="mt-1.5 w-full rounded-lg border border-border-subtle bg-surface px-3 py-2 text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
            />
          </div>
        </div>

        <!-- Ports -->
        <div>
          <div class="flex items-center justify-between">
            <label class="text-xs font-medium text-zinc-300">Port Mappings</label>
            <button
              type="button"
              class="inline-flex items-center gap-1 text-[11px] text-sky-400 hover:text-sky-300"
              @click="addPort"
            >
              <Plus class="h-3 w-3" /> Add Port
            </button>
          </div>
          <div class="mt-1.5 space-y-2">
            <div v-for="(p, idx) in ports" :key="idx" class="flex items-center gap-2">
              <input
                v-model="p.hostPort"
                type="text"
                inputmode="numeric"
                placeholder="Host (e.g. 6379)"
                class="w-full rounded-lg border border-border-subtle bg-surface px-2.5 py-1.5 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
              />
              <span class="text-xs text-zinc-500">:</span>
              <input
                v-model="p.containerPort"
                type="text"
                inputmode="numeric"
                placeholder="Container (e.g. 6379)"
                class="w-full rounded-lg border border-border-subtle bg-surface px-2.5 py-1.5 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
              />
              <button
                v-if="ports.length > 1"
                type="button"
                class="rounded p-1.5 text-zinc-500 hover:bg-zinc-800 hover:text-red-400"
                @click="removePort(idx)"
              >
                <Trash2 class="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        </div>

        <!-- Env Vars -->
        <div>
          <div class="flex items-center justify-between">
            <label class="text-xs font-medium text-zinc-300">Environment Variables</label>
            <button
              type="button"
              class="inline-flex items-center gap-1 text-[11px] text-sky-400 hover:text-sky-300"
              @click="addEnv"
            >
              <Plus class="h-3 w-3" /> Add Variable
            </button>
          </div>
          <div class="mt-1.5 max-h-28 space-y-2 overflow-y-auto">
            <div v-for="(_, idx) in envVars" :key="idx" class="flex items-center gap-2">
              <input
                v-model="envVars[idx]"
                type="text"
                placeholder="KEY=VALUE"
                class="w-full rounded-lg border border-border-subtle bg-surface px-2.5 py-1.5 font-mono text-xs text-zinc-100 placeholder-zinc-500 focus:border-sky-500/60 focus:outline-none"
              />
              <button
                v-if="envVars.length > 1"
                type="button"
                class="rounded p-1.5 text-zinc-500 hover:bg-zinc-800 hover:text-red-400"
                @click="removeEnv(idx)"
              >
                <Trash2 class="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        </div>

        <label class="flex cursor-pointer items-center gap-2 text-xs text-zinc-300">
          <input
            v-model="autoStart"
            type="checkbox"
            class="rounded border-zinc-700 bg-zinc-900 text-sky-500"
          />
          Start container immediately after creation (auto-pulls image if missing)
        </label>

        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            :disabled="creating"
            class="rounded-lg border border-border-subtle bg-surface-panel px-3 py-1.5 text-xs font-medium text-zinc-300 hover:bg-zinc-800 disabled:opacity-40"
            @click="emit('cancel')"
          >
            Cancel
          </button>
          <button
            type="submit"
            :disabled="creating"
            class="flex items-center gap-1.5 rounded-lg bg-sky-500/20 px-3.5 py-1.5 text-xs font-medium text-sky-200 ring-1 ring-sky-500/40 hover:bg-sky-500/30 disabled:opacity-60"
          >
            <Loader2 v-if="creating" class="h-3.5 w-3.5 animate-spin" />
            {{ creating ? "Creating & Pulling..." : "Create Container" }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
