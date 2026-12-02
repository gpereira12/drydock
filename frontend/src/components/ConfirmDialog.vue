<script setup lang="ts">
import { onMounted, onUnmounted } from "vue";
import { AlertTriangle, Loader2, X } from "lucide-vue-next";

const props = withDefaults(
  defineProps<{
    open: boolean;
    title: string;
    description: string;
    confirmLabel: string;
    variant?: "danger" | "warning" | "primary";
    loading?: boolean;
  }>(),
  {
    variant: "primary",
    loading: false,
  }
);

const emit = defineEmits<{
  (e: "confirm"): void;
  (e: "cancel"): void;
}>();

function onKeyDown(e: KeyboardEvent) {
  if (e.key === "Escape" && props.open && !props.loading) {
    emit("cancel");
  }
}

onMounted(() => window.addEventListener("keydown", onKeyDown));
onUnmounted(() => window.removeEventListener("keydown", onKeyDown));

const confirmClasses: Record<"danger" | "warning" | "primary", string> = {
  danger:
    "bg-red-500/20 text-red-200 ring-1 ring-red-500/40 hover:bg-red-500/30",
  warning:
    "bg-amber-500/20 text-amber-200 ring-1 ring-amber-500/40 hover:bg-amber-500/30",
  primary:
    "bg-sky-500/20 text-sky-200 ring-1 ring-sky-500/40 hover:bg-sky-500/30",
};

const iconClasses: Record<"danger" | "warning" | "primary", string> = {
  danger: "bg-red-500/15 text-red-400 ring-red-500/30",
  warning: "bg-amber-500/15 text-amber-400 ring-amber-500/30",
  primary: "bg-sky-500/15 text-sky-400 ring-sky-500/30",
};
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-xs"
    @click.self="!loading && emit('cancel')"
  >
    <div
      role="dialog"
      aria-modal="true"
      class="w-full max-w-md rounded-xl border border-border-subtle bg-surface-elevated p-5 shadow-2xl"
    >
      <div class="flex items-start gap-3">
        <div
          class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg ring-1"
          :class="iconClasses[variant]"
        >
          <AlertTriangle class="h-4 w-4" />
        </div>

        <div class="min-w-0 flex-1">
          <div class="flex items-center justify-between gap-2">
            <h2 class="text-sm font-semibold text-zinc-100">{{ title }}</h2>
            <button
              type="button"
              :disabled="loading"
              class="rounded-md p-1 text-zinc-500 transition hover:bg-zinc-800 hover:text-zinc-200 disabled:opacity-40"
              @click="emit('cancel')"
            >
              <X class="h-4 w-4" />
            </button>
          </div>
          <p class="mt-1.5 text-xs leading-relaxed text-zinc-400">
            {{ description }}
          </p>
        </div>
      </div>

      <div class="mt-5 flex items-center justify-end gap-2">
        <button
          type="button"
          :disabled="loading"
          class="rounded-lg border border-border-subtle bg-surface-panel px-3 py-1.5 text-xs font-medium text-zinc-300 transition hover:bg-zinc-800 disabled:opacity-40"
          @click="emit('cancel')"
        >
          Cancel
        </button>
        <button
          type="button"
          :disabled="loading"
          class="flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-medium transition disabled:opacity-60"
          :class="confirmClasses[variant]"
          @click="emit('confirm')"
        >
          <Loader2 v-if="loading" class="h-3.5 w-3.5 animate-spin" />
          {{ loading ? "Processing..." : confirmLabel }}
        </button>
      </div>
    </div>
  </div>
</template>
