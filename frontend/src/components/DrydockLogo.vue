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
      <linearGradient id="dd-logo-bg" x1="8" y1="6" x2="56" y2="58" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#18181B" />
        <stop offset="100%" stop-color="#09090B" />
      </linearGradient>
      <linearGradient id="dd-logo-cyan" x1="18" y1="16" x2="46" y2="48" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#38BDF8" />
        <stop offset="100%" stop-color="#0284C7" />
      </linearGradient>
    </defs>
    <rect x="4" y="4" width="56" height="56" rx="14" fill="url(#dd-logo-bg)" stroke="#27272A" stroke-width="2.5" />
    <rect x="18" y="16" width="28" height="20" rx="4" fill="url(#dd-logo-cyan)" />
    <line x1="26" y1="20" x2="26" y2="32" stroke="#09090B" stroke-width="2.2" stroke-linecap="round" opacity="0.45" />
    <line x1="32" y1="20" x2="32" y2="32" stroke="#09090B" stroke-width="2.2" stroke-linecap="round" opacity="0.45" />
    <line x1="38" y1="20" x2="38" y2="32" stroke="#09090B" stroke-width="2.2" stroke-linecap="round" opacity="0.45" />
    <path
      d="M14 36V44C14 46.2091 15.7909 48 18 48H46C48.2091 48 50 46.2091 50 44V36"
      stroke="#E4E4E7"
      stroke-width="3"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
    <line x1="22" y1="42" x2="42" y2="42" stroke="#38BDF8" stroke-width="2.5" stroke-linecap="round" />
  </svg>
</template>
