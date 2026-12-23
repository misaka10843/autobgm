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
      <linearGradient id="ab-mikan-anibt-body" x1="12" y1="16" x2="54" y2="56" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#fb923c" />
        <stop offset="52%" stop-color="#f97316" />
        <stop offset="100%" stop-color="#ec4899" />
      </linearGradient>
      <linearGradient id="ab-mikan-leaf" x1="30" y1="6" x2="49" y2="18" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#4ade80" />
        <stop offset="100%" stop-color="#16a34a" />
      </linearGradient>
    </defs>
    <path
      d="M32 15.5c0-6.2 5.4-10.2 14.2-10.2-.6 6.8-5.5 11.1-14.2 10.2Z"
      fill="url(#ab-mikan-leaf)"
    />
    <path
      d="M31.5 16c-3-3.2-6.2-4.4-9.5-3.6"
      stroke="#15803d"
      stroke-width="3"
      stroke-linecap="round"
    />
    <ellipse cx="32" cy="36.5" rx="23" ry="20.5" fill="url(#ab-mikan-anibt-body)" />
    <path
      d="M17.5 28.5c2.2-4 6.2-6.8 11-7.8"
      stroke="#fff"
      stroke-width="2.6"
      stroke-linecap="round"
      stroke-opacity="0.35"
    />
    <path
      d="M21 45.5 30.2 27.6c.8-1.5 2.8-1.5 3.6 0L43 45.5c.7 1.4-.3 3-1.8 3H22.8c-1.5 0-2.5-1.6-1.8-3Z"
      stroke="#fff"
      stroke-width="3"
      stroke-linejoin="round"
    />
    <path
      d="M29.4 34.4 36.2 38.6l-6.8 4.2v-8.4Z"
      fill="#fff"
    />
  </svg>
</template>
