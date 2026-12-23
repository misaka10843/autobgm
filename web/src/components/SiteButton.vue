<script setup lang="ts">
const props = withDefaults(
  defineProps<{
    site: 'anibt' | 'mikan'
    size?: 'sm' | 'md'
    label?: string
    disabled?: boolean
  }>(),
  {
    size: 'md',
    label: '',
    disabled: false,
  },
)

const emit = defineEmits<{
  click: [event: MouseEvent]
}>()
</script>

<template>
  <button
    type="button"
    class="site-btn"
    :class="[
      `site-btn--${props.site}`,
      `site-btn--${props.size}`,
    ]"
    :disabled="props.disabled"
    @click="emit('click', $event)"
  >
    <!-- AniBT mark -->
    <svg
      v-if="props.site === 'anibt'"
      :class="props.size === 'sm' ? 'size-3.5' : 'size-4'"
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
    >
      <path
        d="M5 17.5L10.8 6.2c.5-.9 1.9-.9 2.4 0L19 17.5c.5.9-.2 2-1.2 2h-11.6c-1 0-1.7-1.1-1.2-2Z"
        stroke="currentColor"
        stroke-width="2"
        stroke-linejoin="round"
      />
      <path
        d="M10.5 11.2l3.8 2.3-3.8 2.3v-4.6Z"
        fill="currentColor"
      />
    </svg>
    <!-- Mikan mark -->
    <svg
      v-else
      :class="props.size === 'sm' ? 'size-3.5' : 'size-4'"
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
    >
      <circle cx="12" cy="13.5" r="7" fill="currentColor" fill-opacity="0.22" stroke="currentColor" stroke-width="2" />
      <path d="M12 6.5c0-2 1.6-3.3 3.8-3.5-.2 2.2-1.5 3.6-3.8 3.5Z" fill="currentColor" />
      <path d="M12 6.5c-1.2-.9-2.2-1.2-3.2-1" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
    </svg>
    <span>{{ props.label || (props.site === 'anibt' ? 'AniBT' : 'Mikan') }}</span>
  </button>
</template>
