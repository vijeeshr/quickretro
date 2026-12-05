<script setup lang="ts">
import { computed } from 'vue'

interface Props {
  name?: string
  viewType?: 'Default' | 'Badge' | 'Text'
  showTitle?: boolean
  inactive?: boolean
  truncateBadgeText?: boolean // Todo: Rename to truncateText. // Only applicable for Badge and Text viewTypes.
}

const props = withDefaults(defineProps<Props>(), {
  name: 'Anonymous',
  viewType: 'Default',
  showTitle: true,
  inactive: false,
  truncateBadgeText: true,
})

const avatarText = computed(() => {
  if (!props.name) return ''

  if (props.viewType === 'Badge' || props.viewType === 'Text') {
    return props.name
  }

  let n = props.name.trim().split(/\s+/)
  if (n.length >= 2) return `${n[0][0].toUpperCase()}${n[n.length - 1][0].toUpperCase()}`
  return n[0][0].toUpperCase()
})

const avatarColor = computed(() => {
  if (props.inactive) {
    return '#9ca3af'
  }
  if (props.name) {
    let hash = 0
    const saturation = 50,
      lightness = 60
    for (let i = 0; i < props.name.length; i++) {
      hash = props.name.charCodeAt(i) + ((hash << 5) - hash)
    }
    let h = hash % 360
    return `hsl(${h}, ${saturation}%, ${lightness}%)`
  }
  return 'hsl(0, 0%, 100%)'
})
</script>

<template>
  <div
    class="inline-flex items-center justify-center overflow-hidden"
    :class="[
      viewType === 'Badge' ? 'rounded-md px-3 py-1' : '',
      viewType === 'Default' ? 'rounded-full' : '',
    ]"
    :title="showTitle ? name : undefined"
    :style="{ backgroundColor: viewType === 'Text' ? 'transparent' : avatarColor }"
  >
    <span
      class="font-medium text-xs select-none block"
      :class="[
        (viewType === 'Badge' || viewType === 'Text') && truncateBadgeText
          ? 'truncate max-w-25'
          : '',
        viewType === 'Text' ? '' : 'text-white',
      ]"
      :style="{ color: viewType === 'Text' ? avatarColor : undefined }"
    >
      {{ avatarText }}
    </span>
  </div>
</template>
