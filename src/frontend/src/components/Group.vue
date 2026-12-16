<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import Avatar from './Avatar.vue'
import { MessageResponse } from '../models/Requests'
import { DraftMessage } from '../models/DraftMessage'
import { LikeMessage } from '../models/LikeMessage'
import { logMessage } from '../utils'
import { Menu, MenuButton, MenuItems, MenuItem } from '@headlessui/vue'
import { BoardColumn } from '../models/BoardColumn'
import { useI18n } from 'vue-i18n'
import NewComment from './NewComment.vue'
import Comment from './Comment.vue'
import { useContentEditableLimiter } from '../composables/useContentEditableLimiter'
import { useTypingTrigger } from '../composables/useTypingTrigger'
import { useCardDragDrop } from '../composables/useCardDragDrop'

interface Props {
  id: string
  messages: MessageResponse[]
  comments?: MessageResponse[]
  mask: boolean
  canManage: boolean
  locked: boolean
  currentUserNickname: string
  categories: BoardColumn[]
  showOfflineLikesPanel?: boolean
  isPinned?: boolean
  isSelected?: boolean
  selectedCardCount?: number
  isDragging?: boolean
  isDropTarget?: boolean
  anonymousComment?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  comments: () => [],
  showOfflineLikesPanel: false,
  isPinned: false,
  isSelected: false,
  selectedCardCount: 0,
  isDragging: false,
  isDropTarget: false,
  anonymousComment: false,
})

const emit = defineEmits([
  'updated',
  'deleted',
  'deleteGroup',
  'ungroup',
  'popout',
  'liked',
  'categoryChanged',
  'avatarClicked',
  'comment-added',
  'comment-updated',
  'comment-deleted',
  'comment-discard',
  'comment-invalidContent',
  'toggle-anonymous-comment',
  'typing',
  'invalidContent',
  'discard',
  'pinToggled',
  'offlineLikesChanged',
  'selectToggled',
  'groupHere',
  'dragStarted',
  'dragEntered',
  'dragLeft',
  'dropped',
  'dragEnded',
])

const { t } = useI18n()

const editingId = ref<string | null>(null)
const showComments = ref(false)

const activeMessageForLimiter = computed(() => {
  if (!editingId.value) return props.messages[0] || null
  return props.messages.find(m => m.id === editingId.value) || props.messages[0] || null
})

const getContent = (card: MessageResponse) => {
  if (props.mask && !card.mine && card.msg) {
    return card.msg.slice(0).replaceAll(/[^ ]/g, '*')
  }
  return card.msg
}

const firstCardCat = computed(() => props.messages[0]?.cat ?? '')

const otherCategories = computed(() => {
  return props.categories.filter(c => c.id !== firstCardCat.value)
})

const uniqueUsers = computed(() => {
  const users: { byxid: string; nickname: string }[] = []
  const seen = new Set<string>()

  for (const msg of props.messages) {
    if (!msg.anon && msg.nickname) {
      const key = msg.byxid || msg.nickname
      if (!seen.has(key)) {
        seen.add(key)
        users.push({ byxid: msg.byxid, nickname: msg.nickname })
      }
    }
  }
  return users
})

const stackedAvatars = computed(() => uniqueUsers.value.slice(0, 3))
const remainingAvatarsCount = computed(() => Math.max(0, uniqueUsers.value.length - 3))

const edit = async (event: Event, card: MessageResponse) => {
  if (props.locked) {
    logMessage('Locked! Cannot edit.')
    return
  }
  if (editingId.value !== card.id && card.mine) {
    editingId.value = card.id
    await nextTick()
    ;(event.target as HTMLElement).focus()
  }
}

const save = (event: Event, card: MessageResponse) => {
  if (props.locked) {
    if (editingId.value === card.id) {
      const target = event.target as HTMLElement
      target.innerText = getContent(card)
      editingId.value = null
      emit('discard')
      return
    }
    logMessage('Locked! Cannot save.')
    return
  }
  if (editingId.value === card.id && card.mine) {
    editingId.value = null
    const target = event.target as HTMLElement
    const newText = target.innerText.trim()
    if (card.msg !== newText) {
      const payload: DraftMessage = {
        id: card.id,
        msg: newText,
        cat: card.cat,
        anon: card.anon,
        pid: card.pid,
      }
      emit('updated', payload)
    } else {
      logMessage('No content change. Not dispatching!!')
    }
  }
}

const saveOnEnter = (event: KeyboardEvent, card: MessageResponse) => {
  if (props.locked) {
    logMessage('Locked! Cannot edit.')
    event.preventDefault()
    return
  }
  if (!event.shiftKey) {
    save(event, card)
    event.preventDefault()
  }
}

const removeMessage = (card: MessageResponse) => {
  if (props.locked) {
    logMessage('Locked! Cannot delete.')
    return
  }
  if (card.mine || props.canManage) {
    emit('deleted', card.id, props.id)
  }
}

const popoutMessage = (card: MessageResponse) => {
  if (!props.canManage || props.locked) {
    logMessage('Cannot pop out. Not allowed.')
    return
  }
  emit('popout', { groupId: props.id, card })
}

const ungroup = () => {
  if (!props.canManage || props.locked) {
    logMessage('Cannot ungroup. Not allowed.')
    return
  }
  emit('ungroup', props.id)
}

const deleteGroup = () => {
  if (props.locked) {
    logMessage('Locked! Cannot delete group.')
    return
  }
  if (!props.canManage) {
    logMessage('Cannot delete group. Not allowed.')
    return
  }
  emit('deleteGroup', props.id)
}

const toggleLike = (card: MessageResponse) => {
  if (props.locked) {
    logMessage('Locked! Cannot like/unlike.')
    return
  }
  emit('liked', { msgId: card.id, like: !card.liked } satisfies LikeMessage)
}

const toggleComments = () => {
  showComments.value = !showComments.value
}

const changeCategory = (newCategory: string) => {
  if (props.locked) {
    logMessage('Locked! Cannot change category.')
    return
  }
  if (props.canManage && newCategory !== firstCardCat.value) {
    emit('categoryChanged', {
      groupId: props.id,
      newCategoryId: newCategory,
    })
  }
}

const { onInput } = useContentEditableLimiter({
  nickname: () => props.currentUserNickname,
  category: () => activeMessageForLimiter.value?.cat ?? '',
  anon: () => activeMessageForLimiter.value?.anon ?? false,
  isComment: false,
  onInvalid: msg => emit('invalidContent', msg),
})

const { triggerTyping } = useTypingTrigger(emit)

const onKeyDown = (event: KeyboardEvent, card: MessageResponse) => {
  if (!card.anon) {
    triggerTyping(event)
  }
}

const pinWrapperClass = computed(() => {
  if (props.isPinned) {
    return 'opacity-100'
  }
  if (props.locked) {
    return 'opacity-0'
  }
  if (props.canManage) {
    return 'opacity-100 md:opacity-0 md:group-hover/card-group:opacity-100'
  }
  return 'opacity-0'
})

const pin = () => {
  if (props.locked) {
    logMessage('Locked! Cannot pin.')
    return
  }
  if (props.canManage) {
    emit('pinToggled', props.id)
  }
}

const isSelectedRef = ref(props.isSelected ?? false)
watch(
  () => props.isSelected,
  val => {
    isSelectedRef.value = val ?? false
  }
)

const selectWrapperClass = computed(() => {
  if (!props.canManage) {
    return 'opacity-0 pointer-events-none'
  }
  if (isSelectedRef.value) {
    return 'opacity-100'
  }
  if (props.locked) {
    return 'opacity-0'
  }
  return 'opacity-100 md:opacity-0 md:group-hover/card-group:opacity-100'
})

const showGroupHere = computed(() => {
  if (!props.canManage || props.locked) return false
  const selectedCount = props.selectedCardCount ?? 0
  if (selectedCount === 0) return false
  return !isSelectedRef.value || selectedCount > props.messages.length
})

const groupHere = () => {
  if (!showGroupHere.value) return
  emit('groupHere', { groupId: props.id, messageIds: props.messages.map(message => message.id) })
}

const toggleSelect = () => {
  if (!props.canManage || props.locked) {
    logMessage('Locked! Cannot select.')
    return
  }
  isSelectedRef.value = !isSelectedRef.value
  emit(
    'selectToggled',
    props.messages.map(message => message.id),
    isSelectedRef.value
  )
}

const offlineLikeCount = ref(props.messages[0]?.offline_likes ?? 0)

watch(
  () => props.messages[0]?.offline_likes,
  newValue => {
    offlineLikeCount.value = newValue ?? 0
  }
)

const {
  canDrag,
  isDragArmed,
  armDrag,
  disarmDrag,
  onDragStart,
  onDragEnter,
  onDragOver,
  onDragLeave,
  onDrop,
  onDragEnd,
} = useCardDragDrop({
  canDrag: () => props.canManage && !props.locked,
  isDropTarget: () => props.isDropTarget,
  onDragStart: () =>
    emit('dragStarted', {
      kind: 'group',
      id: props.id,
      messageIds: props.messages.map(m => m.id),
      cat: firstCardCat.value,
    }),
  onDragEnter: () => emit('dragEntered'),
  onDragLeave: () => emit('dragLeft'),
  onDrop: () =>
    emit('dropped', {
      groupId: props.id,
      messageIds: props.messages.map(m => m.id),
    }),
  onDragEnd: () => emit('dragEnded'),
})
</script>

<template>
  <div
    class="group/card-group relative bg-white dark:bg-gray-700 rounded-lg p-3 mb-2.5 shadow-xl border transition-all duration-150"
    :class="[
      props.isDropTarget
        ? 'border-sky-400 dark:border-sky-500 ring-2 ring-sky-400 dark:ring-sky-500 bg-sky-50/70 dark:bg-sky-950/30 scale-[1.01]'
        : 'border-gray-200 dark:border-gray-600/80',
      props.isDragging ? 'opacity-45 scale-[0.98]' : '',
    ]"
    :draggable="canDrag && isDragArmed"
    @dragstart="onDragStart"
    @dragenter="onDragEnter"
    @dragover="onDragOver"
    @dragleave="onDragLeave"
    @drop="onDrop"
    @dragend="onDragEnd"
  >
    <!-- Top-center draggable hook -->
    <div
      v-if="canDrag"
      class="group/draghook absolute -top-2.25 left-1/2 -translate-x-1/2 z-10 bg-white dark:bg-gray-700 border border-gray-200 dark:border-gray-600 rounded-full shadow-md px-1.5 py-0.5 flex items-center justify-center cursor-grab active:cursor-grabbing transition-all duration-150 select-none hover:text-gray-600 dark:hover:text-gray-200"
      :class="
        props.isDragging
          ? 'opacity-100 border-sky-400 dark:border-sky-500 text-sky-500 dark:text-sky-400'
          : 'opacity-70 md:opacity-45 md:group-hover/card-group:opacity-100 text-gray-400 dark:text-gray-400'
      "
      role="button"
      tabindex="0"
      @mousedown.stop="armDrag"
      @mouseup="disarmDrag"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 10"
        fill="currentColor"
        class="w-5 h-2.5"
      >
        <circle cx="3.5" cy="3" r="1.1" />
        <circle cx="8" cy="3" r="1.1" />
        <circle cx="12.5" cy="3" r="1.1" />
        <circle cx="17" cy="3" r="1.1" />
        <circle cx="21.5" cy="3" r="1.1" />
        <circle cx="3.5" cy="7" r="1.1" />
        <circle cx="8" cy="7" r="1.1" />
        <circle cx="12.5" cy="7" r="1.1" />
        <circle cx="17" cy="7" r="1.1" />
        <circle cx="21.5" cy="7" r="1.1" />
      </svg>
    </div>
    <!-- Select / Group Icon Section (Straddling the top-left border) -->
    <div
      class="absolute -top-2 -left-2 z-10 bg-white dark:bg-gray-700 border border-gray-200 dark:border-gray-600 rounded-full shadow-md flex flex-col items-center p-0.5"
      :class="[
        selectWrapperClass,
        isSelectedRef && !showGroupHere
          ? 'bg-emerald-50 dark:bg-emerald-950/40 border-emerald-300 dark:border-emerald-600'
          : '',
      ]"
    >
      <button
        class="group/tooltip relative focus:outline-hidden rounded-full p-0.5 flex items-center justify-center transition-colors"
        :class="[
          props.locked ? 'cursor-default' : 'cursor-pointer',
          isSelectedRef
            ? 'text-emerald-500 dark:text-emerald-400'
            : 'text-gray-300 dark:text-gray-500 hover:text-gray-500 dark:hover:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-600',
        ]"
        :aria-label="isSelectedRef ? t('dashboard.group.deselect') : t('dashboard.group.select')"
        :aria-describedby="`group-select-tooltip-${props.id}`"
        @click.stop="toggleSelect"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="currentColor"
          class="w-3.5 h-3.5"
        >
          <path
            fill-rule="evenodd"
            d="M2.25 12c0-5.385 4.365-9.75 9.75-9.75s9.75 4.365 9.75 9.75-4.365 9.75-9.75 9.75S2.25 17.385 2.25 12Zm13.36-1.814a.75.75 0 1 0-1.22-.872l-3.236 4.53L9.53 12.22a.75.75 0 0 0-1.06 1.06l2.25 2.25a.75.75 0 0 0 1.14-.094l3.74-5.25Z"
            clip-rule="evenodd"
          />
        </svg>
        <span
          :id="`group-select-tooltip-${props.id}`"
          role="tooltip"
          class="pointer-events-none absolute left-full top-1/2 -translate-y-1/2 ml-2 z-20 whitespace-nowrap rounded-md bg-gray-900 dark:bg-gray-800 px-2 py-1 text-xs font-medium text-white shadow-md opacity-0 transition-opacity duration-150 group-hover/tooltip:opacity-100 group-focus-visible/tooltip:opacity-100"
        >
          {{ isSelectedRef ? t('dashboard.group.deselect') : t('dashboard.group.select') }}
        </span>
      </button>
      <button
        v-if="showGroupHere"
        class="group/tooltip relative focus:outline-hidden rounded-full p-0.5 items-center justify-center transition-colors mt-0.5 flex md:hidden md:group-hover/card-group:flex text-gray-300 dark:text-gray-500 hover:text-sky-500 dark:hover:text-sky-400 hover:bg-sky-100/60 dark:hover:bg-sky-950/60"
        :class="[props.locked ? 'cursor-default' : 'cursor-pointer']"
        :aria-label="t('dashboard.group.create')"
        :aria-describedby="`group-here-tooltip-${props.id}`"
        @click.stop="groupHere"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="currentColor"
          class="w-3.5 h-3.5"
        >
          <path stroke="none" d="M0 0h24v24H0z" fill="none" />
          <path
            d="M20.894 17.553a1 1 0 0 1 -.447 1.341l-8 4a1 1 0 0 1 -.894 0l-8 -4a1 1 0 0 1 .894 -1.788l7.553 3.774l7.554 -3.775a1 1 0 0 1 1.341 .447m0 -4a1 1 0 0 1 -.447 1.341l-8 4a1 1 0 0 1 -.894 0l-8 -4a1 1 0 0 1 .894 -1.788l7.552 3.775l7.554 -3.775a1 1 0 0 1 1.341 .447m0 -4a1 1 0 0 1 -.447 1.341l-8 4a1 1 0 0 1 -.894 0l-8 -4a1 1 0 0 1 .894 -1.788l7.552 3.775l7.554 -3.775a1 1 0 0 1 1.341 .447m-8.887 -8.552q .056 0 .111 .007l.111 .02l.086 .024l.012 .006l.012 .002l.029 .014l.05 .019l.016 .009l.012 .005l8 4a1 1 0 0 1 0 1.788l-8 4a1 1 0 0 1 -.894 0l-8 -4a1 1 0 0 1 0 -1.788l8 -4l.011 -.005l.018 -.01l.078 -.032l.011 -.002l.013 -.006l.086 -.024l.11 -.02l.056 -.005z"
          />
        </svg>
        <span
          :id="`group-here-tooltip-${props.id}`"
          role="tooltip"
          class="pointer-events-none absolute left-full top-1/2 -translate-y-1/2 ml-2 z-20 whitespace-nowrap rounded-md bg-gray-900 dark:bg-gray-800 px-2 py-1 text-xs font-medium text-white shadow-md opacity-0 transition-opacity duration-150 group-hover/tooltip:opacity-100 group-focus-visible/tooltip:opacity-100"
        >
          {{ t('dashboard.group.create') }}
        </span>
      </button>
      <button
        v-if="canManage && !props.locked"
        class="group/tooltip relative focus:outline-hidden rounded-full p-0.5 items-center justify-center transition-colors mt-0.5 flex md:hidden md:group-hover/card-group:flex text-gray-300 dark:text-gray-500 hover:text-sky-500 dark:hover:text-sky-400 hover:bg-sky-100/60 dark:hover:bg-sky-950/60"
        :class="[props.locked ? 'cursor-default' : 'cursor-pointer']"
        :aria-label="t('dashboard.group.undo')"
        :aria-describedby="`group-ungroup-tooltip-${props.id}`"
        @click="ungroup"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          class="w-3.5 h-3.5"
        >
          <path stroke="none" d="M0 0h24v24H0z" fill="none" />
          <path d="M12 4l-8 4l8 4l8 -4l-8 -4" />
          <path d="M4 12l8 4" />
          <path d="M4 16l8 4" />
          <path d="M22 22l-5 -5" class="text-red-500" />
          <path d="M17 22l5 -5" class="text-red-500" />
        </svg>
        <span
          :id="`group-ungroup-tooltip-${props.id}`"
          role="tooltip"
          class="pointer-events-none absolute left-full top-1/2 -translate-y-1/2 ml-2 z-20 whitespace-nowrap rounded-md bg-gray-900 dark:bg-gray-800 px-2 py-1 text-xs font-medium text-white shadow-md opacity-0 transition-opacity duration-150 group-hover/tooltip:opacity-100 group-focus-visible/tooltip:opacity-100"
        >
          {{ t('dashboard.group.undo') }}
        </span>
      </button>
    </div>

    <!-- Pin Icon Section (Straddling the top-right border) -->
    <div class="absolute -top-2 -right-2 z-10" :class="pinWrapperClass">
      <button
        v-if="props.canManage"
        class="focus:outline-hidden bg-white dark:bg-gray-700 border border-gray-200 dark:border-gray-600 rounded-full p-1 shadow-md flex items-center justify-center"
        :class="[
          props.locked ? 'cursor-default' : 'cursor-pointer',
          props.isPinned
            ? 'text-blue-400 dark:text-sky-400 '
            : 'text-gray-300 dark:text-gray-500 hover:text-gray-500 dark:hover:text-gray-300',
        ]"
        @click.stop="pin"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="currentColor"
          class="w-3.5 h-3.5"
        >
          <path stroke="none" d="M0 0h24v24H0z" fill="none" />
          <path
            d="M15.113 3.21l.094 .083l5.5 5.5a1 1 0 0 1 -1.175 1.59l-3.172 3.171l-1.424 3.797a1 1 0 0 1 -.158 .277l-.07 .08l-1.5 1.5a1 1 0 0 1 -1.32 .082l-.095 -.083l-2.793 -2.792l-3.793 3.792a1 1 0 0 1 -1.497 -1.32l.083 -.094l3.792 -3.793l-2.792 -2.793a1 1 0 0 1 -.083 -1.32l.083 -.094l1.5 -1.5a1 1 0 0 1 .258 -.187l.098 -.042l3.796 -1.425l3.171 -3.17a1 1 0 0 1 1.497 -1.26z"
          />
        </svg>
      </button>
      <div
        v-else-if="props.isPinned"
        class="bg-white dark:bg-gray-700 border border-gray-200 dark:border-gray-600 rounded-full p-1 shadow-md text-blue-500 dark:text-sky-400 flex items-center justify-center"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="currentColor"
          class="w-3.5 h-3.5"
        >
          <path stroke="none" d="M0 0h24v24H0z" fill="none" />
          <path
            d="M15.113 3.21l.094 .083l5.5 5.5a1 1 0 0 1 -1.175 1.59l-3.172 3.171l-1.424 3.797a1 1 0 0 1 -.158 .277l-.07 .08l-1.5 1.5a1 1 0 0 1 -1.32 .082l-.095 -.083l-2.793 -2.792l-3.793 3.792a1 1 0 0 1 -1.497 -1.32l.083 -.094l3.792 -3.793l-2.792 -2.793a1 1 0 0 1 -.083 -1.32l.083 -.094l1.5 -1.5a1 1 0 0 1 .258 -.187l.098 -.042l3.796 -1.425l3.171 -3.17a1 1 0 0 1 1.497 -1.26z"
          />
        </svg>
      </div>
    </div>
    <!-- Stacked Individual Messages -->
    <div class="space-y-2 mb-2">
      <div
        v-for="card in messages"
        :key="card.id"
        class="group/msg relative bg-white dark:bg-gray-700 rounded-md p-1 border"
        :class="
          editingId === card.id && card.mine
            ? card.anon
              ? 'border-purple-400 dark:border-white'
              : 'border-sky-400 dark:border-white'
            : 'border-transparent'
        "
      >
        <!-- Message Content -->
        <div class="text-gray-500 pb-1 dark:text-white" :class="{ 'blur-xs': mask && !card.mine }">
          <article
            class="min-h-4 text-center wrap-break-word focus:outline-hidden"
            :class="[
              editingId === card.id
                ? 'cursor-auto'
                : card.mine && !locked
                  ? 'cursor-pointer'
                  : 'cursor-default',
            ]"
            :contenteditable="
              editingId === card.id && card.mine && !(locked && editingId === card.id)
            "
            @click="edit($event, card)"
            @blur="save($event, card)"
            @keydown.enter="saveOnEnter($event, card)"
            @keydown="onKeyDown($event, card)"
            @input="onInput"
          >
            {{ getContent(card) }}
          </article>
        </div>

        <!-- Individual Message Action Panel -->
        <div class="flex items-center justify-between gap-1 text-gray-400 min-w-0">
          <!-- Left actions: Delete, Pop-out -->
          <div class="flex items-center space-x-1 shrink-0">
            <!-- Pop-Out Button -->
            <button
              v-if="canManage"
              class="group/tooltip relative p-0.5 rounded-md hover:text-gray-600 dark:hover:text-gray-200 transition-colors focus:outline-hidden cursor-pointer"
              :aria-label="t('dashboard.group.popout')"
              :aria-describedby="`group-popout-tooltip-${props.id}-${card.id}`"
              @click.stop="popoutMessage(card)"
            >
              <svg
                xmlns="http://www.w3.org/2000/svg"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
                class="w-4 h-4"
              >
                <path stroke="none" d="M0 0h24v24H0z" fill="none" />
                <path d="M7 9.5l-3 1.5l8 4l8 -4l-3 -1.5" />
                <path d="M4 15l8 4l8 -4" />
                <path d="M12 11v-7" />
                <path d="M9 7l3 -3l3 3" />
              </svg>
              <span
                :id="`group-popout-tooltip-${props.id}-${card.id}`"
                role="tooltip"
                class="pointer-events-none absolute bottom-full left-0 mb-1.5 z-20 whitespace-nowrap rounded-md bg-gray-900 dark:bg-gray-800 px-2 py-1 text-xs font-medium text-white shadow-md opacity-0 transition-opacity duration-150 group-hover/tooltip:opacity-100 group-focus-visible/tooltip:opacity-100"
              >
                {{ t('dashboard.group.popout') }}
              </span>
            </button>
          </div>

          <!-- Delete Button -->
          <button
            v-if="card.mine || canManage"
            class="p-0.5 rounded-md hover:text-gray-600 dark:hover:text-gray-200 transition-colors focus:outline-hidden cursor-pointer"
            @click.stop="removeMessage(card)"
          >
            <svg
              xmlns="http://www.w3.org/2000/svg"
              fill="none"
              viewBox="0 0 24 24"
              stroke-width="1.5"
              stroke="currentColor"
              class="w-4 h-4"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M14.74 9l-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 01-2.244 2.077H8.084a2.25 2.25 0 01-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 00-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 013.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 00-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 00-7.5 0"
              />
            </svg>
          </button>

          <!-- Like Button -->
          <button
            class="inline-flex items-center gap-0.5 p-0.5 rounded-md hover:text-gray-600 dark:hover:text-gray-200 transition-colors focus:outline-hidden cursor-pointer"
            @click.stop="toggleLike(card)"
          >
            <svg
              xmlns="http://www.w3.org/2000/svg"
              fill="none"
              viewBox="0 0 24 24"
              stroke-width="1.5"
              stroke="currentColor"
              class="w-4 h-4"
              :class="{ 'text-blue-500 dark:text-blue-400': card.liked }"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M6.633 10.5c.806 0 1.533-.446 2.031-1.08a9.041 9.041 0 012.861-2.4c.723-.384 1.35-.956 1.653-1.715a4.498 4.498 0 00.322-1.672V3a.75.75 0 01.75-.75A2.25 2.25 0 0116.5 4.5c0 1.152-.26 2.243-.723 3.218-.266.558.107 1.282.725 1.282h3.126c1.026 0 1.945.694 2.054 1.715.045.422.068.85.068 1.285a11.95 11.95 0 01-2.649 7.521c-.388.482-.987.729-1.605.729H13.48c-.483 0-.964-.078-1.423-.23l-3.114-1.04a4.501 4.501 0 00-1.423-.23H5.904M14.25 9h2.25M5.904 18.75c.083.205.173.405.27.602.197.4-.078.898-.523.898h-.908c-.889 0-1.713-.518-1.972-1.368a12 12 0 01-.521-3.507c0-1.553.295-3.036.831-4.398C3.387 10.203 4.167 9.75 5 9.75h1.053c.472 0 .745.556.5.96a8.958 8.958 0 00-1.302 4.665c0 1.194.232 2.333.654 3.375z"
              />
            </svg>
            <span
              v-if="card.likes + card.offline_likes > 0"
              class="cursor-default text-xs leading-none text-red-500 dark:text-red-400 select-none"
            >
              {{ card.likes + card.offline_likes }}
            </span>
          </button>

          <!-- Right side: Avatar -->
          <div
            class="ml-auto flex items-center min-w-0 max-w-[calc(100%-2.5rem)] cursor-pointer shrink overflow-hidden"
            @click="emit('avatarClicked', { byxid: card.byxid, nickname: card.nickname })"
          >
            <Avatar
              :name="card.anon ? t('common.anonymous') : card.nickname"
              view-type="Text"
              class="text-xs truncate max-w-full"
            />
          </div>
        </div>
      </div>
    </div>

    <!-- Group Action Footer -->
    <div
      class="flex items-center text-gray-500 pt-2 border-t border-gray-100 dark:border-gray-600/60"
    >
      <!-- Comment button and count display -->
      <div class="relative inline-flex ml-1 min-w-0 shrink" @click="toggleComments">
        <svg
          xmlns="http://www.w3.org/2000/svg"
          fill="none"
          viewBox="0 0 24 24"
          stroke-width="1.5"
          stroke="currentColor"
          class="w-6 h-6 cursor-pointer dark:text-gray-200 mr-1"
        >
          <path
            stroke-linecap="round"
            stroke-linejoin="round"
            d="M12 20.25c4.97 0 9-3.694 9-8.25s-4.03-8.25-9-8.25S3 7.444 3 12c0 2.104.859 4.023 2.273 5.48.432.447.74 1.04.586 1.641a4.483 4.483 0 0 1-.923 1.785A5.969 5.969 0 0 0 6 21c1.282 0 2.47-.402 3.445-1.087.81.22 1.668.337 2.555.337Z"
          />
        </svg>
        <span
          :class="{ invisible: (comments?.length ?? 0) === 0 }"
          class="absolute -top-0.5 -left-1.5 cursor-default bg-sky-500 text-white text-xs rounded-full w-4 h-4 flex items-center justify-center select-none"
        >
          {{ (comments?.length ?? 0) > 9 ? '9+' : comments?.length }}
        </span>
      </div>

      <!-- Delete group button -->
      <svg
        xmlns="http://www.w3.org/2000/svg"
        fill="none"
        viewBox="0 0 24 24"
        stroke-width="1.5"
        stroke="currentColor"
        class="w-6 h-6 cursor-pointer dark:text-gray-200 mr-1"
        :class="{ invisible: !props.canManage }"
        @click="deleteGroup"
      >
        <path
          stroke-linecap="round"
          stroke-linejoin="round"
          d="M14.74 9l-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 01-2.244 2.077H8.084a2.25 2.25 0 01-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 00-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 013.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 00-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 00-7.5 0"
        />
      </svg>

      <!-- Move / Change category button -->
      <div
        class="relative"
        :class="{ invisible: !props.canManage || otherCategories.length === 0 }"
      >
        <Menu as="div" class="relative z-50 text-left flex justify-center items-center">
          <MenuButton>
            <svg
              xmlns="http://www.w3.org/2000/svg"
              fill="none"
              viewBox="0 0 24 24"
              stroke-width="1.5"
              stroke="currentColor"
              class="w-6 h-6 cursor-pointer dark:text-gray-200"
              :class="{ invisible: !props.canManage }"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M15.75 9V5.25A2.25 2.25 0 0 0 13.5 3h-6a2.25 2.25 0 0 0-2.25 2.25v13.5A2.25 2.25 0 0 0 7.5 21h6a2.25 2.25 0 0 0 2.25-2.25V15m3 0 3-3m0 0-3-3m3 3H9"
              />
            </svg>
          </MenuButton>

          <transition
            enter-active-class="transition duration-100 ease-out"
            enter-from-class="transform scale-95 opacity-0"
            enter-to-class="transform scale-100 opacity-100"
            leave-active-class="transition duration-75 ease-in"
            leave-from-class="transform scale-100 opacity-100"
            leave-to-class="transform scale-95 opacity-0"
          >
            <MenuItems
              class="absolute left-6 top-1 min-w-max origin-top-right rounded-md bg-transparent border-0 space-y-0.5 focus:outline-hidden"
            >
              <MenuItem v-for="otherCategory in otherCategories" :key="otherCategory.id">
                <button
                  :class="[
                    `bg-${otherCategory.color}-400 hover:bg-${otherCategory.color}-500`,
                    `text-white`,
                    `dark:bg-${otherCategory.color}-800 dark:hover:bg-${otherCategory.color}-600`,
                    `dark:text-${otherCategory.color}-100`,
                    'group flex w-full items-center justify-center rounded-md text-xs px-1 cursor-pointer',
                  ]"
                  @click="changeCategory(otherCategory.id)"
                >
                  {{
                    otherCategory.isDefault
                      ? t(`dashboard.columns.${otherCategory.id}`)
                      : otherCategory.text
                  }}
                </button>
              </MenuItem>
            </MenuItems>
          </transition>
        </Menu>
      </div>

      <!-- Horizontally Stacked Avatars (up to 3) -->
      <div
        v-if="stackedAvatars.length > 0"
        class="ml-auto flex items-center -space-x-2 overflow-hidden"
      >
        <Avatar
          v-for="u in stackedAvatars"
          :key="u.byxid || u.nickname"
          :name="u.nickname"
          class="w-6 h-6 dark:border-gray-700 cursor-pointer shrink-0"
          @click="emit('avatarClicked', { byxid: u.byxid, nickname: u.nickname })"
        />
        <div
          v-if="remainingAvatarsCount > 0"
          class="w-6 h-6 rounded-full bg-gray-200 dark:bg-gray-600 text-gray-700 dark:text-gray-200 text-[10px] font-bold flex items-center justify-center border-2 border-white dark:border-gray-700 select-none cursor-default shrink-0"
          :title="`${remainingAvatarsCount} more`"
        >
          +{{ remainingAvatarsCount }}
        </div>
      </div>
      <div
        v-else
        class="inline-flex items-center justify-center overflow-hidden rounded-full bg-gray-300 dark:bg-white/30 text-gray-600 dark:text-white ml-auto w-6 h-6 cursor-pointer shrink-0"
        :title="t('common.anonymous')"
        @click="emit('avatarClicked', { byxid: '', nickname: '' })"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          class="w-5 h-5"
        >
          <path d="M14 18a2 2 0 0 0-4 0" />
          <path
            d="m19 11-2.11-6.657a2 2 0 0 0-2.752-1.148l-1.276.61A2 2 0 0 1 12 4H8.5a2 2 0 0 0-1.925 1.456L5 11"
          />
          <path d="M2 11h20" />
          <circle cx="17" cy="18" r="3" />
          <circle cx="7" cy="18" r="3" />
        </svg>
      </div>
    </div>

    <!-- Comments panel -->
    <div
      v-if="showComments"
      class="border-t border-gray-200 dark:border-gray-600/60 mt-2 pt-2 space-y-2"
    >
      <NewComment
        v-if="!props.locked && messages.length > 0"
        :parent-id="messages[0].id"
        :category="firstCardCat"
        :locked="locked"
        :nickname="props.currentUserNickname"
        :anonymous="props.anonymousComment"
        @added="emit('comment-added', $event)"
        @invalid-content="emit('comment-invalidContent', $event)"
        @typing="emit('typing')"
        @toggle-anonymous="emit('toggle-anonymous-comment')"
      ></NewComment>

      <template v-if="comments?.length">
        <Comment
          v-for="comment in comments"
          :key="comment.id"
          :comment="comment"
          :mask="mask"
          :current-user-nickname="currentUserNickname"
          :can-manage="props.canManage"
          :locked="locked"
          @updated="emit('comment-updated', $event)"
          @deleted="emit('comment-deleted', $event)"
          @discard="emit('comment-discard', $event)"
          @invalid-content="emit('comment-invalidContent', $event)"
          @typing="emit('typing')"
        />
      </template>
    </div>
  </div>
</template>
