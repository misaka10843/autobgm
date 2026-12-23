<script setup lang="ts">
withDefaults(defineProps<{ class?: string }>(), {
  class: 'size-7',
})
</script>

<template>
  <svg
    xmlns="http://www.w3.org/2000/svg"
    viewBox="0 0 64 64"
    fill="none"
    :class="$props.class"
    aria-hidden="true"
  >
    <defs>
      <linearGradient id="autobgm-logo-grad" x1="8" y1="4" x2="56" y2="60" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#6366f1" />
        <stop offset="100%" stop-color="#ec4899" />
      </linearGradient>
    </defs>
    <rect width="64" height="64" rx="16" fill="url(#autobgm-logo-grad)" />
    <path
      d="M25 21.5c0-1.58 1.74-2.55 3.08-1.72l16.4 10.5c1.24.79 1.24 2.65 0 3.44l-16.4 10.5C26.74 45.05 25 44.08 25 42.5v-21Z"
      fill="#fff"
    />
    <path
      d="M17 20c-3.5 3.6-5.5 7.7-5.5 12s2 8.4 5.5 12"
      stroke="#fff"
      stroke-width="3.2"
      stroke-linecap="round"
      stroke-opacity="0.85"
    />
  </svg>
</template>
