<script setup lang="ts">
import { nextTick, onUnmounted, ref, watch } from "vue";
import { Terminal as XTerm } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import {
  X,
  RefreshCw,
  Terminal,
  FileText,
  Info,
} from "lucide-vue-next";
import ContainerInspectTab from "./ContainerInspectTab.vue";
import type {
  ContainerInspect,
  ContainerSummary,
  TerminalSession,
} from "../../bindings/drydock/internal/domain/models.js";

export type DrawerTab = "logs" | "terminal" | "inspect";

const props = defineProps<{
  container: ContainerSummary | null;
  initialTab: DrawerTab;
  fetchLogs: (id: string, tail?: number) => Promise<string>;
  inspectContainer: (id: string) => Promise<ContainerInspect>;
  getTerminalSession: (id: string) => Promise<TerminalSession>;
}>();

const emit = defineEmits<{
  (e: "close"): void;
}>();

const activeTab = ref<DrawerTab>("logs");
const logsContent = ref("");
const logsLoading = ref(false);
const inspectData = ref<ContainerInspect | null>(null);
const inspectLoading = ref(false);

const termContainer = ref<HTMLElement | null>(null);
let term: XTerm | null = null;
let fitAddon: FitAddon | null = null;
let ws: WebSocket | null = null;

function disposeTerminal() {
  if (ws) {
    ws.close();
    ws = null;
  }
  if (term) {
    term.dispose();
    term = null;
    fitAddon = null;
  }
}

async function loadLogs() {
  if (!props.container) return;
  logsLoading.value = true;
  try {
    logsContent.value = await props.fetchLogs(props.container.id, 300);
  } catch (err) {
    logsContent.value = `Failed to load logs: ${String(err)}`;
  } finally {
    logsLoading.value = false;
  }
}

async function loadInspect() {
  if (!props.container) return;
  inspectLoading.value = true;
  try {
    inspectData.value = await props.inspectContainer(props.container.id);
  } catch {
    inspectData.value = null;
  } finally {
    inspectLoading.value = false;
  }
}

async function connectTerminal() {
  disposeTerminal();
  if (!props.container || props.container.state !== "running") return;
  await nextTick();
  if (!termContainer.value) return;

  term = new XTerm({
    cursorBlink: true,
    fontSize: 12,
    fontFamily: "SF Mono, JetBrains Mono, ui-monospace, monospace",
    theme: {
      background: "#09090b",
      foreground: "#e4e4e7",
      cursor: "#38bdf8",
      selectionBackground: "#38bdf833",
      black: "#18181b",
      red: "#f87171",
      green: "#4ade80",
      yellow: "#facc15",
      blue: "#60a5fa",
      magenta: "#c084fc",
      cyan: "#38bdf8",
      white: "#f4f4f5",
    },
  });
  fitAddon = new FitAddon();
  term.loadAddon(fitAddon);
  term.open(termContainer.value);
  fitAddon.fit();
  term.focus();

  try {
    const sess = await props.getTerminalSession(props.container.id);
    term.writeln(`\x1b[36mConnected to ${props.container.name} (sh)...\x1b[0m`);
    ws = new WebSocket(sess.url);
    ws.onmessage = (ev) => {
      if (typeof ev.data === "string") {
        term?.write(ev.data.replace(/\n/g, "\r\n"));
      }
    };
    ws.onclose = () => {
      term?.writeln("\r\n\x1b[33m[session closed]\x1b[0m");
    };
    term.onData((data) => {
      if (ws && ws.readyState === WebSocket.OPEN) {
        if (data === "\r") {
          term?.write("\r\n");
          ws.send("\n");
        } else {
          term?.write(data);
          ws.send(data);
        }
      }
    });
  } catch (err) {
    term.writeln(`\x1b[31mFailed to connect: ${String(err)}\x1b[0m`);
  }
}

watch(
  () => [props.container?.id, props.initialTab] as const,
  ([id, tab]) => {
    disposeTerminal();
    if (!id) return;
    activeTab.value = tab;
    if (tab === "logs") void loadLogs();
    if (tab === "inspect") void loadInspect();
    if (tab === "terminal") void connectTerminal();
  },
  { immediate: true }
);

watch(activeTab, (tab) => {
  if (!props.container) return;
  if (tab !== "terminal") disposeTerminal();
  if (tab === "logs") void loadLogs();
  if (tab === "inspect") void loadInspect();
  if (tab === "terminal") void connectTerminal();
});

onUnmounted(() => {
  disposeTerminal();
});
</script>

<template>
  <div
    v-if="container"
    class="fixed inset-0 z-40 flex justify-end bg-black/60 backdrop-blur-xs"
    @click.self="emit('close')"
  >
    <div
      class="flex h-full w-full max-w-3xl flex-col border-l border-border-subtle bg-surface shadow-2xl"
    >
      <!-- Header -->
      <div class="flex items-center justify-between border-b border-border-subtle px-5 py-3.5">
        <div class="min-w-0">
          <div class="truncate text-sm font-semibold text-zinc-100">{{ container.name }}</div>
          <div class="font-mono text-[11px] text-zinc-500">
            {{ container.shortId }} • {{ container.state }}
          </div>
        </div>

        <div class="flex items-center gap-2">
          <div class="flex rounded-lg border border-border-subtle bg-surface-elevated p-0.5 text-xs">
            <button
              type="button"
              class="flex items-center gap-1.5 rounded-md px-2.5 py-1 transition"
              :class="activeTab === 'logs' ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:text-zinc-200'"
              @click="activeTab = 'logs'"
            >
              <FileText class="h-3.5 w-3.5" /> Logs
            </button>
            <button
              type="button"
              class="flex items-center gap-1.5 rounded-md px-2.5 py-1 transition"
              :class="activeTab === 'terminal' ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:text-zinc-200'"
              @click="activeTab = 'terminal'"
            >
              <Terminal class="h-3.5 w-3.5" /> Terminal
            </button>
            <button
              type="button"
              class="flex items-center gap-1.5 rounded-md px-2.5 py-1 transition"
              :class="activeTab === 'inspect' ? 'bg-sky-500/20 text-sky-300' : 'text-zinc-400 hover:text-zinc-200'"
              @click="activeTab = 'inspect'"
            >
              <Info class="h-3.5 w-3.5" /> Inspect
            </button>
          </div>

          <button
            type="button"
            class="rounded-md p-1.5 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
            @click="emit('close')"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
      </div>

      <!-- LOGS TAB -->
      <div v-if="activeTab === 'logs'" class="flex min-h-0 flex-1 flex-col">
        <div class="flex items-center justify-between border-b border-border-subtle bg-surface-elevated/50 px-5 py-2">
          <span class="font-mono text-[11px] text-zinc-500">Last 300 lines</span>
          <button
            type="button"
            class="flex items-center gap-1.5 rounded-md border border-border-subtle px-2.5 py-1 text-xs text-zinc-300 hover:bg-zinc-800"
            @click="loadLogs"
          >
            <RefreshCw class="h-3.5 w-3.5" :class="{ 'animate-spin': logsLoading }" />
            Refresh
          </button>
        </div>
        <pre
          class="flex-1 overflow-auto p-4 font-mono text-xs leading-relaxed whitespace-pre-wrap text-zinc-300"
        >{{ logsLoading ? "Loading logs..." : logsContent || "No logs output." }}</pre>
      </div>

      <!-- TERMINAL TAB -->
      <div v-else-if="activeTab === 'terminal'" class="flex min-h-0 flex-1 flex-col p-3">
        <div
          v-if="container.state !== 'running'"
          class="flex flex-1 items-center justify-center text-xs text-zinc-500"
        >
          Start this container to open an interactive shell session.
        </div>
        <div v-else ref="termContainer" class="h-full w-full overflow-hidden rounded-lg border border-border-subtle bg-surface p-2" />
      </div>

      <!-- INSPECT TAB -->
      <ContainerInspectTab
        v-else
        :container="container"
        :inspect-data="inspectData"
        :loading="inspectLoading"
      />
    </div>
  </div>
</template>
