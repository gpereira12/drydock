<script setup lang="ts">
withDefaults(
  defineProps<{
    size?: number;
  }>(),
  {
    size: 28,
  }
);
</script>

<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 64 64"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    aria-label="Drydock logo"
  >
    <defs>
      <linearGradient id="dd-logo-navy" x1="0" y1="0" x2="0" y2="64" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#1E40AF" />
        <stop offset="100%" stop-color="#0F172A" />
      </linearGradient>
    </defs>
    <rect x="4" y="4" width="56" height="56" rx="14" fill="url(#dd-logo-navy)" stroke="#3B82F6" stroke-opacity="0.45" stroke-width="1.5" />
    <rect x="16" y="15" width="32" height="20" rx="4" fill="#FFFFFF" />
    <rect x="23" y="19" width="3" height="12" rx="1.5" fill="#1E3A8A" />
    <rect x="30.5" y="19" width="3" height="12" rx="1.5" fill="#1E3A8A" />
    <rect x="38" y="19" width="3" height="12" rx="1.5" fill="#1E3A8A" />
    <path
      d="M14 33V45C14 46.6569 15.3431 48 17 48H47C48.6569 48 50 46.6569 50 45V33"
      stroke="#FFFFFF"
      stroke-width="4"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
    <line x1="21" y1="41" x2="43" y2="41" stroke="#38BDF8" stroke-width="3.2" stroke-linecap="round" />
  </svg>
</template>
