<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CategoryDefinition } from '../models/CategoryDefinition'
import { MAX_CATEGORY_TEXT_LENGTH } from '../utils/appConfig'

const props = defineProps<{ categories: CategoryDefinition[] }>()

const emit = defineEmits(['category-text-update', 'category-toggle', 'categories-reorder', 'valid'])

const { t } = useI18n()

const localCategories = computed(() => {
  return props.categories.map(col => ({ ...col }))
})

const isCategorySelectionValid = computed(() => {
  return localCategories.value.some(c => c.enabled === true)
})

const dragSourceIndex = ref<number | null>(null)
const dragOverIndex = ref<number | null>(null)
const justDroppedId = ref<string | null>(null)
let dropHighlightTimer: ReturnType<typeof setTimeout> | null = null

onBeforeUnmount(() => {
  if (dropHighlightTimer !== null) {
    clearTimeout(dropHighlightTimer)
  }
})

// Drag handlers
const onDragStart = (index: number, event: DragEvent) => {
  dragSourceIndex.value = index
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', String(index))
  }
}

const onDragEnter = (index: number, event: DragEvent) => {
  event.preventDefault()
  if (dragSourceIndex.value !== null) {
    dragOverIndex.value = index
  }
}

// Fired when dragging over another item
const onDragOver = (index: number, event: DragEvent) => {
  event.preventDefault() // allow dropping
  if (event.dataTransfer) {
    event.dataTransfer.dropEffect = 'move'
  }
  if (dragSourceIndex.value !== null && dragOverIndex.value !== index) {
    dragOverIndex.value = index
  }
}

const onDragLeave = (index: number, event: DragEvent) => {
  const currentTarget = event.currentTarget as HTMLElement | null
  const relatedTarget = event.relatedTarget as Node | null
  if (currentTarget && relatedTarget && currentTarget.contains(relatedTarget)) {
    return
  }
  if (dragOverIndex.value === index) {
    dragOverIndex.value = null
  }
}

const onDrop = (targetIndex: number, event: DragEvent) => {
  event.preventDefault()
  const sourceIndex = dragSourceIndex.value
  dragSourceIndex.value = null
  dragOverIndex.value = null

  if (sourceIndex === null || sourceIndex === targetIndex) return

  // Move item in array
  const updatedCategories = [...localCategories.value]
  const moved = updatedCategories.splice(sourceIndex, 1)[0]
  updatedCategories.splice(targetIndex, 0, moved)
  // Update positions
  updatedCategories.forEach((c, i) => (c.pos = i + 1))

  // Briefly highlight the settled row
  justDroppedId.value = moved.id
  if (dropHighlightTimer !== null) {
    clearTimeout(dropHighlightTimer)
  }
  dropHighlightTimer = setTimeout(() => {
    justDroppedId.value = null
    dropHighlightTimer = null
  }, 350)

  emit('categories-reorder', updatedCategories)
}

const onDragEnd = () => {
  dragSourceIndex.value = null
  dragOverIndex.value = null
}

const toggleCategory = (id: string) => {
  const cat = localCategories.value.find(c => c.id === id)
  if (cat) {
    emit('category-toggle', {
      id: id,
      enabled: !cat.enabled,
    })
    emit('valid', isCategorySelectionValid.value)
  }
}

const updateCategoryText = (id: string, event: Event) => {
  let value = (event.target as HTMLInputElement)?.value ?? ''
  if (value.length > MAX_CATEGORY_TEXT_LENGTH) {
    value = value.slice(0, MAX_CATEGORY_TEXT_LENGTH)
  }
  emit('category-text-update', {
    id: id,
    text: value,
  })
}
</script>

<template>
  <TransitionGroup name="category-list" tag="ul" class="relative space-y-2 text-sm">
    <li
      v-for="(cat, index) in localCategories"
      :key="cat.id"
      class="relative flex items-center space-x-1 rounded-md px-1 py-0.5 transition-all duration-150"
      :class="{
        'scale-[0.98] bg-gray-100 opacity-40 dark:bg-gray-800/60': dragSourceIndex === index,
        'bg-sky-50 dark:bg-sky-900/25':
          dragOverIndex === index && dragSourceIndex !== null && dragSourceIndex !== index,
        'bg-sky-100/80 ring-1 ring-sky-300 dark:bg-sky-900/40 dark:ring-sky-700':
          justDroppedId === cat.id && dragSourceIndex === null,
      }"
      draggable="true"
      @dragstart="onDragStart(index, $event)"
      @dragenter="onDragEnter(index, $event)"
      @dragover="onDragOver(index, $event)"
      @dragleave="onDragLeave(index, $event)"
      @drop="onDrop(index, $event)"
      @dragend="onDragEnd"
    >
      <!-- Drop insertion indicator -->
      <div
        v-if="dragOverIndex === index && dragSourceIndex !== null && dragSourceIndex !== index"
        class="pointer-events-none absolute inset-x-0 h-0.5 rounded-full bg-sky-500 shadow-[0_0_6px_rgba(14,165,233,0.6)] dark:bg-sky-400"
        :class="index < dragSourceIndex ? '-top-1.5' : '-bottom-1.5'"
      />

      <!-- Drag handle -->
      <svg
        xmlns="http://www.w3.org/2000/svg"
        fill="none"
        viewBox="0 0 24 24"
        stroke-width="2"
        stroke="currentColor"
        class="h-6 w-6 shrink-0 cursor-move transition-colors"
        :class="
          dragSourceIndex === index
            ? 'text-sky-500 dark:text-sky-400'
            : 'text-gray-500 hover:text-gray-900 dark:text-gray-400 dark:hover:text-gray-200'
        "
      >
        <path
          stroke-linecap="round"
          stroke-linejoin="round"
          d="M8 9h.01M16 9h.01M8 15h.01M16 15h.01"
        />
      </svg>

      <!-- Enable/Disable Button -->
      <button v-if="cat.enabled" class="cursor-pointer" @click="toggleCategory(cat.id)">
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="currentColor"
          class="w-6 h-6"
          :class="cat.colorClass"
        >
          <path
            fill-rule="evenodd"
            d="M2.25 12c0-5.385 4.365-9.75 9.75-9.75s9.75 4.365 9.75 9.75-4.365 9.75-9.75 9.75S2.25 17.385 2.25 12Zm13.36-1.814a.75.75 0 1 0-1.22-.872l-3.236 4.53L9.53 12.22a.75.75 0 0 0-1.06 1.06l2.25 2.25a.75.75 0 0 0 1.14-.094l3.75-5.25Z"
            clip-rule="evenodd"
          />
        </svg>
      </button>

      <button v-else class="cursor-pointer" @click="toggleCategory(cat.id)">
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="currentColor"
          class="w-6 h-6 text-gray-500"
        >
          <path
            fill-rule="evenodd"
            d="M12 2.25c-5.385 0-9.75 4.365-9.75 9.75s4.365 9.75 9.75 9.75 9.75-4.365 9.75-9.75S17.385 2.25 12 2.25Zm-1.72 6.97a.75.75 0 1 0-1.06 1.06L10.94 12l-1.72 1.72a.75.75 0 1 0 1.06 1.06L12 13.06l1.72 1.72a.75.75 0 1 0 1.06-1.06L13.06 12l1.72-1.72a.75.75 0 1 0-1.06-1.06L12 10.94l-1.72-1.72Z"
            clip-rule="evenodd"
          />
        </svg>
      </button>

      <!-- Text Input -->
      <input
        :id="cat.id"
        type="text"
        :value="cat.text"
        :maxlength="MAX_CATEGORY_TEXT_LENGTH"
        :placeholder="t(`dashboard.columns.${cat.id}`)"
        class="w-full rounded-md focus:outline-hidden focus:border focus:border-gray-200 focus:ring-gray-200 dark:text-slate-200 dark:bg-gray-900 dark:focus:border-gray-800 dark:focus:ring-gray-800"
        @input="updateCategoryText(cat.id, $event)"
      />
    </li>
  </TransitionGroup>
  <p
    v-show="!isCategorySelectionValid"
    class="text-sm text-red-600 dark:text-red-300 mt-2 select-none"
  >
    {{ t('common.invalidColumnSelection') }}
  </p>
</template>

<style scoped>
.category-list-move {
  transition: transform 220ms cubic-bezier(0.2, 0, 0, 1);
}
</style>
