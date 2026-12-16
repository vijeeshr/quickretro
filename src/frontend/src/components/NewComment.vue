<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { logMessage } from '../utils'
import { DraftMessage } from '../models/DraftMessage'
import { useContentEditableLimiter } from '../composables/useContentEditableLimiter'
import { useTypingTrigger } from '../composables/useTypingTrigger'

const props = withDefaults(
  defineProps<{
    parentId: string
    category: string
    locked: boolean // Todo: Probably not needed here. Parent can control the display.
    nickname: string
    anonymous?: boolean
  }>(),
  {
    anonymous: false,
  }
)
const emit = defineEmits(['added', 'invalidContent', 'typing', 'toggleAnonymous'])

const { t } = useI18n()

const add = (event: Event) => {
  if (props.locked) {
    logMessage('Locked! Cannot add comment.')
    return
  }

  const el = event.target as HTMLElement
  const msg = el.innerText.trim()

  if (
    msg.length === 0 ||
    /^(\u200B|\u200C|\u200D|\uFEFF)*$/.test(msg) // Check if contains only zero-width chars
  ) {
    logMessage('discarding empty new comment...')
    el.innerText = ''
    return
  }

  const payload: DraftMessage = {
    id: crypto.randomUUID(),
    msg: msg,
    cat: props.category,
    anon: props.anonymous,
    pid: props.parentId,
  }

  emit('added', payload)

  el.innerText = ''
}

const addOnEnter = (event: KeyboardEvent) => {
  if (!event.shiftKey) {
    add(event)
    event.preventDefault()
  }
}

const { onInput } = useContentEditableLimiter({
  nickname: () => props.nickname,
  category: () => props.category,
  anon: () => props.anonymous,
  isComment: true,
  onInvalid: msg => emit('invalidContent', msg),
})

const { triggerTyping } = useTypingTrigger(emit)

const onKeyDown = (event: KeyboardEvent) => {
  // Trigger the throttled typing event only for non-anonymous comments
  if (!props.anonymous) {
    triggerTyping(event)
  }
}

const vFocus = {
  mounted: (el: HTMLElement) => {
    el.focus()
  },
}
</script>

<template>
  <div class="mt-2">
    <article
      v-focus
      class="w-full border dark:border-gray-400 rounded-lg p-2 text-sm resize-none text-gray-500 dark:text-white min-h-14 wrap-break-word focus:outline-hidden cursor-auto"
      :class="
        anonymous
          ? 'border-purple-300 focus:border-purple-400 dark:focus:border-purple-300'
          : 'focus:border-sky-400 dark:focus:border-white'
      "
      :contenteditable="!locked"
      @blur="add"
      @keydown.enter="addOnEnter"
      @keydown="onKeyDown"
      @input="onInput"
    ></article>
    <div class="flex justify-end mt-1">
      <button
        type="button"
        role="switch"
        :aria-checked="anonymous"
        :aria-label="t('dashboard.commentAnonymously')"
        :title="t('dashboard.commentAnonymously')"
        class="inline-flex items-center gap-1.5 px-1.5 py-0.5 rounded-full text-[11px] font-medium transition-colors cursor-pointer select-none border"
        :class="
          anonymous
            ? 'bg-purple-50 dark:bg-purple-900/40 border-purple-400 text-purple-600 dark:text-purple-200'
            : 'bg-gray-50 dark:bg-gray-700 border-gray-200 dark:border-gray-500 text-gray-500 dark:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-600'
        "
        @mousedown.prevent
        @click="emit('toggleAnonymous')"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          class="w-3.5 h-3.5 shrink-0"
        >
          <path d="M14 18a2 2 0 0 0-4 0" />
          <path
            d="m19 11-2.11-6.657a2 2 0 0 0-2.752-1.148l-1.276.61A2 2 0 0 1 12 4H8.5a2 2 0 0 0-1.925 1.456L5 11"
          />
          <path d="M2 11h20" />
          <circle cx="17" cy="18" r="3" />
          <circle cx="7" cy="18" r="3" />
        </svg>
        <span>{{ t('common.anonymous') }}</span>
        <span
          class="inline-flex items-center w-5 h-3 rounded-full transition-colors p-0.5"
          :class="anonymous ? 'bg-purple-500' : 'bg-gray-300 dark:bg-gray-500'"
        >
          <span
            class="w-2 h-2 rounded-full bg-white transition-transform"
            :class="anonymous ? 'translate-x-2' : 'translate-x-0'"
          />
        </span>
      </button>
    </div>
  </div>
</template>
