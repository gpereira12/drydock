<script setup lang="ts">
import { computed, ref } from "vue";
import { ZoomIn, ZoomOut, RotateCcw } from "lucide-vue-next";
import type {
  ContainerStats,
  ContainerSummary,
} from "../../bindings/drydock/internal/domain/models.js";
import type { DrawerTab } from "./ContainerDrawer.vue";

export interface MapGroup {
  name: string;
  items: ContainerSummary[];
}

const props = defineProps<{
  groups: MapGroup[];
  containerStats: Record<string, ContainerStats>;
}>();

const emit = defineEmits<{
  (e: "open-drawer", container: ContainerSummary, tab: DrawerTab): void;
}>();

const zoom = ref(1);
const panX = ref(0);
const panY = ref(0);
const dragging = ref(false);
const dragStart = ref({ x: 0, y: 0 });
const hoveredId = ref<string | null>(null);

function startPan(e: MouseEvent) {
  if ((e.target as HTMLElement).closest("[data-node]")) return;
  dragging.value = true;
  dragStart.value = { x: e.clientX - panX.value, y: e.clientY - panY.value };
}

function onPan(e: MouseEvent) {
  if (!dragging.value) return;
  panX.value = e.clientX - dragStart.value.x;
  panY.value = e.clientY - dragStart.value.y;
}

function endPan() {
  dragging.value = false;
}

function resetView() {
  zoom.value = 1;
  panX.value = 0;
  panY.value = 0;
}

function formatMem(bytes: number): string {
  if (!bytes || bytes <= 0) return "";
  const mb = bytes / (1024 * 1024);
  return mb >= 1024 ? `${(mb / 1024).toFixed(1)} GB` : `${mb.toFixed(0)} MB`;
}

function formatPortPill(c: ContainerSummary): string {
  const ports = c.ports ?? [];
  if (ports.length === 0) return "";
  const first = ports[0].replace("/tcp", "").replace(":", " → ");
  return ports.length > 1 ? `${first} +${ports.length - 1}` : first;
}

const layout = computed(() => {
  const cardW = 264;
  const cardH = 74;
  const rowGap = 88;
  const groupPadX = 18;
  const groupPadTop = 34;
  const groupPadBottom = 14;
  const groupGapY = 24;

  const groupBoxes: { name: string; x: number; y: number; w: number; h: number }[] = [];
  const containerNodes: {
    container: ContainerSummary;
    x: number;
    y: number;
    w: number;
    h: number;
    portPill: string;
  }[] = [];

  const netSet = new Set<string>();
  let cursorY = 32;

  for (const grp of props.groups) {
    if (grp.items.length === 0) continue;
    const gX = 290;
    const gY = cursorY;
    const gW = cardW + groupPadX * 2;
    const gH = groupPadTop + grp.items.length * rowGap - (rowGap - cardH) + groupPadBottom;

    groupBoxes.push({ name: grp.name, x: gX, y: gY, w: gW, h: gH });

    grp.items.forEach((c, idx) => {
      for (const n of c.networks ?? []) netSet.add(n);
      containerNodes.push({
        container: c,
        x: gX + groupPadX,
        y: gY + groupPadTop + idx * rowGap,
        w: cardW,
        h: cardH,
        portPill: formatPortPill(c),
      });
    });

    cursorY += gH + groupGapY;
  }

  const networks = Array.from(netSet).sort();
  const totalH = Math.max(cursorY + 24, networks.length * 88 + 64, 400);
  const hostNode = { x: 36, y: totalH / 2 - 34, w: 156, h: 68 };

  const netStartY = (totalH - networks.length * 84) / 2;
  const networkNodes = networks.map((name, idx) => ({
    name,
    x: 696,
    y: Math.max(36, netStartY + idx * 84),
    w: 196,
    h: 54,
  }));

  const netMap = new Map(networkNodes.map((n) => [n.name, n]));

  const edges: {
    id: string;
    d: string;
    active: boolean;
    label: string;
    lx: number;
    ly: number;
    sourceId: string;
    targetId: string;
  }[] = [];

  for (const cn of containerNodes) {
    const isRunning = cn.container.state === "running";
    const cy = cn.y + cn.h / 2;

    const exposedPorts = (cn.container.ports ?? []).filter((p) => p.includes(":"));
    if (exposedPorts.length > 0) {
      const x1 = hostNode.x + hostNode.w;
      const y1 = hostNode.y + hostNode.h / 2;
      const x2 = cn.x;
      const y2 = cy;
      const dx = (x2 - x1) * 0.5;
      const portLabel = ":" + exposedPorts[0].split(":")[0];
      edges.push({
        id: `host-${cn.container.id}`,
        d: `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`,
        active: isRunning,
        label: portLabel,
        lx: (x1 + x2) / 2,
        ly: (y1 + y2) / 2,
        sourceId: "localhost",
        targetId: cn.container.id,
      });
    }

    for (const netName of cn.container.networks ?? []) {
      const nn = netMap.get(netName);
      if (!nn) continue;
      const x1 = cn.x + cn.w;
      const y1 = cy;
      const x2 = nn.x;
      const y2 = nn.y + nn.h / 2;
      const dx = (x2 - x1) * 0.5;
      edges.push({
        id: `${cn.container.id}-${netName}`,
        d: `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`,
        active: isRunning,
        label: "",
        lx: 0,
        ly: 0,
        sourceId: cn.container.id,
        targetId: `net:${netName}`,
      });
    }
  }

  return {
    width: 940,
    height: totalH,
    hostNode,
    groupBoxes,
    containerNodes,
    networkNodes,
    edges,
  };
});

const isHighDensityMap = computed(() => layout.value.edges.length > 60);

function isEdgeHighlighted(edge: { sourceId: string; targetId: string }): boolean {
  if (!hoveredId.value) return false;
  return edge.sourceId === hoveredId.value || edge.targetId === hoveredId.value;
}
</script>

<template>
  <div
    class="relative flex h-full w-full flex-col overflow-hidden rounded-xl border border-border-subtle bg-surface select-none"
    :class="dragging ? 'cursor-grabbing' : 'cursor-grab'"
    @mousedown="startPan"
    @mousemove="onPan"
    @mouseup="endPan"
    @mouseleave="endPan"
  >
    <!-- Zoom Controls -->
    <div
      class="absolute top-3 right-3 z-10 flex items-center gap-1 rounded-lg border border-border-subtle bg-surface-elevated/90 p-1 shadow-lg backdrop-blur-xs"
    >
      <button
        type="button"
        title="Zoom in"
        class="rounded p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
        @click="zoom = Math.min(1.8, +(zoom + 0.15).toFixed(2))"
      >
        <ZoomIn class="h-3.5 w-3.5" />
      </button>
      <span class="px-1 font-mono text-[10px] text-zinc-400">
        {{ Math.round(zoom * 100) }}%
      </span>
      <button
        type="button"
        title="Zoom out"
        class="rounded p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
        @click="zoom = Math.max(0.5, +(zoom - 0.15).toFixed(2))"
      >
        <ZoomOut class="h-3.5 w-3.5" />
      </button>
      <button
        type="button"
        title="Reset view"
        class="rounded p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
        @click="resetView"
      >
        <RotateCcw class="h-3.5 w-3.5" />
      </button>
    </div>

    <svg class="h-full w-full">
      <g :transform="`translate(${panX}, ${panY}) scale(${zoom})`">
        <!-- Group Containers (Stack / Image / Custom) -->
        <g v-for="gb in layout.groupBoxes" :key="gb.name">
          <rect
            :x="gb.x"
            :y="gb.y"
            :width="gb.w"
            :height="gb.h"
            rx="14"
            fill="var(--color-surface-panel)"
            fill-opacity="0.4"
            stroke="var(--color-border-strong)"
            stroke-width="1.2"
            stroke-dasharray="5 5"
          />
          <text
            :x="gb.x + 16"
            :y="gb.y + 21"
            class="fill-sky-400 font-mono text-[10px] font-semibold uppercase tracking-wider"
          >
            {{ gb.name }}
          </text>
        </g>

        <!-- Edges -->
        <g v-for="edge in layout.edges" :key="edge.id">
          <path
            :d="edge.d"
            fill="none"
            :stroke="
              isEdgeHighlighted(edge)
                ? '#38bdf8'
                : edge.active
                  ? '#0ea5e9'
                  : '#3f3f46'
            "
            :stroke-width="isEdgeHighlighted(edge) ? 2.5 : edge.active ? 1.8 : 1.2"
            :stroke-opacity="
              hoveredId && !isEdgeHighlighted(edge) ? 0.2 : edge.active ? 0.85 : 0.45
            "
            :class="
              edge.active
                ? !isHighDensityMap || isEdgeHighlighted(edge)
                  ? 'dd-flow-edge'
                  : 'dd-static-dash'
                : ''
            "
          />
          <g v-if="edge.label">
            <rect
              :x="edge.lx - 24"
              :y="edge.ly - 10"
              width="48"
              height="18"
              rx="6"
              fill="var(--color-surface-elevated)"
              stroke="#0ea5e9"
              stroke-opacity="0.5"
              stroke-width="1"
            />
            <text
              :x="edge.lx"
              :y="edge.ly + 2"
              text-anchor="middle"
              class="fill-sky-400 font-mono text-[10px] font-medium"
            >
              {{ edge.label }}
            </text>
          </g>
        </g>

        <!-- Localhost Node -->
        <g
          data-node="localhost"
          class="cursor-pointer"
          @mouseenter="hoveredId = 'localhost'"
          @mouseleave="hoveredId = null"
        >
          <rect
            :x="layout.hostNode.x"
            :y="layout.hostNode.y"
            :width="layout.hostNode.w"
            :height="layout.hostNode.h"
            rx="12"
            fill="var(--color-surface-elevated)"
            stroke="#38bdf8"
            stroke-width="1.5"
          />
          <text
            :x="layout.hostNode.x + 16"
            :y="layout.hostNode.y + 29"
            class="fill-current text-xs font-semibold text-zinc-100"
          >
            Localhost
          </text>
          <text
            :x="layout.hostNode.x + 16"
            :y="layout.hostNode.y + 47"
            class="fill-zinc-500 font-mono text-[10px]"
          >
            Host Ports
          </text>
        </g>

        <!-- Shipping Container Nodes -->
        <g
          v-for="cn in layout.containerNodes"
          :key="cn.container.id"
          data-node="container"
          class="cursor-pointer"
          @mouseenter="hoveredId = cn.container.id"
          @mouseleave="hoveredId = null"
          @click="emit('open-drawer', cn.container, 'logs')"
        >
          <!-- Outer shipping container frame -->
          <rect
            :x="cn.x"
            :y="cn.y"
            :width="cn.w"
            :height="cn.h"
            rx="8"
            fill="var(--color-surface-elevated)"
            :stroke="
              hoveredId === cn.container.id
                ? '#38bdf8'
                : cn.container.state === 'running'
                  ? '#22c55e'
                  : 'var(--color-border-strong)'
            "
            :stroke-width="hoveredId === cn.container.id ? 2 : 1.5"
          />
          <!-- Corrugated shipping container vertical ribs (subtle right-side texture) -->
          <line
            v-for="rx in [cn.x + cn.w - 42, cn.x + cn.w - 30, cn.x + cn.w - 18]"
            :key="rx"
            :x1="rx"
            :y1="cn.y + 10"
            :x2="rx"
            :y2="cn.y + cn.h - 10"
            stroke="var(--color-border-subtle)"
            stroke-width="2"
            stroke-linecap="round"
            opacity="0.7"
          />
          <!-- Top & bottom container steel rails -->
          <line
            :x1="cn.x + 10"
            :y1="cn.y + 5"
            :x2="cn.x + cn.w - 10"
            :y2="cn.y + 5"
            stroke="var(--color-border-subtle)"
            stroke-width="1.5"
            stroke-linecap="round"
          />
          <line
            :x1="cn.x + 10"
            :y1="cn.y + cn.h - 5"
            :x2="cn.x + cn.w - 10"
            :y2="cn.y + cn.h - 5"
            stroke="var(--color-border-subtle)"
            stroke-width="1.5"
            stroke-linecap="round"
          />

          <circle
            :cx="cn.x + 16"
            :cy="cn.y + 24"
            r="4"
            :fill="cn.container.state === 'running' ? '#22c55e' : '#71717a'"
          />
          <text
            :x="cn.x + 28"
            :y="cn.y + 28"
            class="fill-current text-xs font-semibold text-zinc-100"
          >
            {{
              cn.container.name.length > 22
                ? cn.container.name.slice(0, 22) + "…"
                : cn.container.name
            }}
          </text>
          <text
            :x="cn.x + 16"
            :y="cn.y + 45"
            class="fill-zinc-500 font-mono text-[10px]"
          >
            {{
              cn.container.state === "running" && containerStats[cn.container.id]
                ? `${containerStats[cn.container.id].cpuPercent.toFixed(1)}% CPU • ${formatMem(containerStats[cn.container.id].memoryUsage)}`
                : cn.container.state
            }}
          </text>
          <text
            v-if="cn.portPill"
            :x="cn.x + 16"
            :y="cn.y + 61"
            class="fill-sky-400 font-mono text-[10px] font-medium"
          >
            port {{ cn.portPill }}
          </text>
        </g>

        <!-- Docker Network Nodes -->
        <g
          v-for="nn in layout.networkNodes"
          :key="nn.name"
          data-node="network"
          class="cursor-pointer"
          @mouseenter="hoveredId = `net:${nn.name}`"
          @mouseleave="hoveredId = null"
        >
          <rect
            :x="nn.x"
            :y="nn.y"
            :width="nn.w"
            :height="nn.h"
            rx="10"
            fill="var(--color-surface-panel)"
            :stroke="hoveredId === `net:${nn.name}` ? '#818cf8' : 'var(--color-border-strong)'"
            stroke-width="1.4"
          />
          <text
            :x="nn.x + 14"
            :y="nn.y + 23"
            class="fill-indigo-400 font-mono text-[10px]"
          >
            NETWORK
          </text>
          <text
            :x="nn.x + 14"
            :y="nn.y + 40"
            class="fill-current text-xs font-medium text-zinc-200"
          >
            {{ nn.name.length > 20 ? nn.name.slice(0, 20) + "…" : nn.name }}
          </text>
        </g>
      </g>
    </svg>
  </div>
</template>

<style scoped>
.dd-flow-edge {
  stroke-dasharray: 6 6;
  animation: dd-dash 1.2s linear infinite;
}

.dd-static-dash {
  stroke-dasharray: 6 6;
}

@keyframes dd-dash {
  to {
    stroke-dashoffset: -12;
  }
}
</style>
