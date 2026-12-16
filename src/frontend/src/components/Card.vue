<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import Avatar from './Avatar.vue'
import { MessageResponse } from '../models/Requests'
import { DraftMessage } from '../models/DraftMessage'
import { LikeMessage } from '../models/LikeMessage'
import { logMessage } from '../utils'
import {
  Menu,
  MenuButton,
  MenuItems,
  MenuItem,
  Popover,
  PopoverButton,
  PopoverPanel,
} from '@headlessui/vue'
import { BoardColumn } from '../models/BoardColumn'
import { CategoryChangeMessage } from '../models/CategoryChangeMessage'
import { useI18n } from 'vue-i18n'
import NewComment from './NewComment.vue'
import Comment from './Comment.vue'
import { useContentEditableLimiter } from '../composables/useContentEditableLimiter'
import { useTypingTrigger } from '../composables/useTypingTrigger'
import { useCardDragDrop } from '../composables/useCardDragDrop'
import { OFFLINE_LIKES_MAX_COUNT } from '../utils/appConfig'

// "currentUserNickname", "card.cat" only used to calculate message size in bytes. "category" already passed with "card.cat".
// Message size calc and trimming only done when editing.
// Only a message's content and category are actually updated in the backend
interface Props {
  card: MessageResponse // Todo: Change name of model. Or use a different model.
  comments?: MessageResponse[]
  mask: boolean
  canManage: boolean
  locked: boolean
  currentUserNickname: string // Only used for message size calc
  categories: BoardColumn[]
  showOfflineLikesPanel: boolean
  isPinned: boolean
  isSelected?: boolean
  selectedCardCount?: number
  isDragging?: boolean
  isDropTarget?: boolean
  anonymousComment?: boolean
}
const props = defineProps<Props>()
const emit = defineEmits([
  'updated',
  'deleted',
  'discard',
  'invalidContent',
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
  'offlineLikesChanged',
  'pinToggled',
  'selectToggled',
  'groupHere',
  'dragStarted',
  'dragEntered',
  'dragLeft',
  'dropped',
  'dragEnded',
])

const { t } = useI18n()

const editing = ref(false)
const showComments = ref(false)

const offlineLikeCount = ref(props.card.offline_likes)
const totalLikes = computed(() => props.card.likes + props.card.offline_likes)
const hasOfflineLikes = computed(() => props.card.offline_likes > 0)

const isPlusActive = ref(false)
const isMinusActive = ref(false)

watch(
  () => props.card.offline_likes,
  newValue => {
    offlineLikeCount.value = newValue
  }
)

const manageable = computed(() => props.card.mine || props.canManage)

const content = computed(() => {
  if (props.mask && !props.card.mine && props.card.msg) {
    return props.card.msg.slice(0).replaceAll(/[^ ]/g, '*')
  }
  return props.card.msg
})

const otherCategories = computed(() => {
  return props.categories.filter(c => c.id !== props.card.cat)
})

const pinWrapperClass = computed(() => {
  if (props.isPinned) {
    return 'opacity-100'
  }
  if (props.locked) {
    return 'opacity-0'
  }
  if (props.canManage) {
    // Unlocked board + Unpinned card + Board Owner:
    // - On mobile (screens < md): Always show it (opacity-100)
    // - On larger screens (screens >= md): Hide it initially, show only on hover
    return 'opacity-100 md:opacity-0 md:group-hover:opacity-100'
  }
  return 'opacity-0'
})

const isSelectedRef = ref(props.isSelected ?? false)

watch(
  () => props.isSelected,
  val => {
    isSelectedRef.value = val ?? false
  }
)

const showGroupHere = computed(() => {
  if (!props.canManage || props.locked) {
    return false
  }
  const count = props.selectedCardCount ?? 0
  if (count === 0) {
    return false
  }
  // Don't show "Group here" on a card that is the only one selected
  if (isSelectedRef.value && count === 1) {
    return false
  }
  return true
})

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
  return 'opacity-100 md:opacity-0 md:group-hover:opacity-100'
})

const toggleSelect = () => {
  if (!props.canManage || props.locked) {
    logMessage('Locked! Cannot select.')
    return
  }
  isSelectedRef.value = !isSelectedRef.value
  emit('selectToggled', props.card.id, isSelectedRef.value)
}

const groupHere = () => {
  if (props.locked) {
    logMessage('Locked! Cannot group.')
    return
  }
  emit('groupHere', props.card.id)
}

const edit = async (event: Event) => {
  if (props.locked) {
    logMessage('Locked! Cannot edit.')
    return
  }
  // Todo: figure out what's going on here. Simplify the condition to remove dups.
  if (!editing.value && props.card.mine) {
    editing.value = true
    await nextTick()
    ;(event.target as HTMLElement).focus()
  }
  if (!editing.value && props.card.mine && !props.mask) {
    editing.value = true
    await nextTick()
    ;(event.target as HTMLElement).focus()
  }
}

const save = (event: Event) => {
  if (props.locked) {
    if (editing.value) {
      // Board lock received when the user is editing a message.
      // The message will be forcefully discarded.
      const target = event.target as HTMLElement
      target.innerText = content.value // Discard new changes by reseting value back to original..TODO: Check what happens when Mask is ON..the *** shouldn't be updated.
      editing.value = false
      emit('discard')
      return
    }
    logMessage('Locked! Cannot save.')
    return
  }
  if (editing.value && props.card.mine) {
    editing.value = false
    if (props.card.msg !== (event.target as HTMLElement).innerText.trim()) {
      const payload: DraftMessage = {
        id: props.card.id,
        msg: (event.target as HTMLElement).innerText.trim(),
        cat: props.card.cat,
        anon: props.card.anon,
        pid: props.card.pid,
      }
      emit('updated', payload)
    } else {
      logMessage('No content change. Not dispatching!!')
      // logMessage('[old value]', props.card.msg, '[new value]', (event.target as HTMLElement).innerText.trim())
    }
  }
}

const saveOnEnter = (event: KeyboardEvent) => {
  if (props.locked) {
    logMessage('Locked! Cannot edit.')
    event.preventDefault()
    return
  }
  if (!event.shiftKey) {
    save(event)
    event.preventDefault()
  }
}

const toggleLike = () => {
  if (props.locked) {
    logMessage('Locked! Cannot like/unlike.')
    return
  }
  const payload: LikeMessage = {
    msgId: props.card.id,
    like: !props.card.liked,
  }
  emit('liked', payload)
}

const toggleComments = () => {
  showComments.value = !showComments.value
}

const isIncrementDisabled = computed(() => {
  return props.locked || offlineLikeCount.value >= OFFLINE_LIKES_MAX_COUNT
})

const incrementOfflineLikes = () => {
  if (props.locked) {
    logMessage('Locked! Cannot change offline likes.')
    return
  }
  offlineLikeCount.value++
  isPlusActive.value = true
  triggerDebouncedEmitForOfflineLikeCount()
}

const decrementOfflineLikes = () => {
  if (props.locked) {
    logMessage('Locked! Cannot change offline likes.')
    return
  }
  if (offlineLikeCount.value > 0) {
    offlineLikeCount.value--
    isMinusActive.value = true
    triggerDebouncedEmitForOfflineLikeCount()
  }
}

const eraseAllOfflineLikes = () => {
  if (props.locked) {
    logMessage('Locked! Cannot change offline likes.')
    return
  }
  offlineLikeCount.value = 0
  emit('offlineLikesChanged', props.card.id, offlineLikeCount.value)
}

// Custom debounce tracker
let debounceTimer: ReturnType<typeof setTimeout> | null = null

const triggerDebouncedEmitForOfflineLikeCount = () => {
  // Clear any existing pending emits while the user is actively clicking
  if (debounceTimer) clearTimeout(debounceTimer)

  // Wait 200ms after the last click before notifying the parent component
  debounceTimer = setTimeout(() => {
    isPlusActive.value = false
    isMinusActive.value = false

    if (offlineLikeCount.value !== props.card.offline_likes) {
      emit('offlineLikesChanged', props.card.id, offlineLikeCount.value)
    }
  }, 200)
}

const remove = () => {
  if (props.locked) {
    logMessage('Locked! Cannot delete.')
    return
  }
  if (manageable.value) {
    emit('deleted', props.card.id)
  }
}

const pin = () => {
  if (props.locked) {
    logMessage('Locked! Cannot pin.')
    return
  }
  if (props.canManage) {
    emit('pinToggled', props.card.id)
  }
}

const changeCategory = (newCategory: string, oldCategory: string) => {
  if (props.locked) {
    logMessage('Locked! Cannot change category.')
    return
  }
  if (manageable.value && newCategory !== oldCategory) {
    const payload: CategoryChangeMessage = {
      msgId: props.card.id,
      newCategoryId: newCategory,
      oldCategoryId: oldCategory,
    }
    emit('categoryChanged', payload)
  }
}

const { onInput } = useContentEditableLimiter({
  nickname: () => props.currentUserNickname,
  category: () => props.card.cat,
  anon: () => props.card.anon,
  isComment: false,
  onInvalid: msg => emit('invalidContent', msg),
})

const { triggerTyping } = useTypingTrigger(emit)

const onKeyDown = (event: KeyboardEvent) => {
  if (!props.card.anon) {
    // Trigger the throttled typing event
    triggerTyping(event)
  }
}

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
  canDrag: () => (props.canManage || props.card.mine) && !props.locked,
  canDrop: () => props.canManage && !props.locked,
  isDropTarget: () => Boolean(props.isDropTarget),
  onDragStart: () =>
    emit('dragStarted', {
      kind: 'card',
      id: props.card.id,
      messageIds: [props.card.id],
      cat: props.card.cat,
    }),
  onDragEnter: () => emit('dragEntered'),
  onDragLeave: () => emit('dragLeft'),
  onDrop: () => emit('dropped', props.card.id),
  onDragEnd: () => emit('dragEnded'),
})
</script>

<template>
  <div
    class="group relative bg-white dark:bg-gray-700 rounded-lg p-3 mb-2.5 shadow-xl border transition-all duration-150"
    :class="[
      editing && card.mine
        ? card.anon
          ? 'border-purple-400 dark:border-white'
          : 'border-sky-400 dark:border-white'
        : 'border-transparent',
      props.isDragging ? 'opacity-45 scale-[0.98]' : '',
      props.isDropTarget
        ? 'ring-2 ring-sky-400 dark:ring-sky-500 bg-sky-50/70 dark:bg-sky-950/30 scale-[1.01]'
        : '',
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
          : 'opacity-70 md:opacity-45 md:group-hover:opacity-100 text-gray-400 dark:text-gray-400'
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
      <!-- Select card button -->
      <button
        class="group/tooltip relative focus:outline-hidden rounded-full p-0.5 flex items-center justify-center transition-colors"
        :class="[
          props.locked ? 'cursor-default' : 'cursor-pointer',
          isSelectedRef
            ? 'text-emerald-500 dark:text-emerald-400'
            : 'text-gray-300 dark:text-gray-500 hover:text-gray-500 dark:hover:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-600',
        ]"
        :aria-label="isSelectedRef ? t('dashboard.group.deselect') : t('dashboard.group.select')"
        :aria-describedby="`card-select-tooltip-${props.card.id}`"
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
          :id="`card-select-tooltip-${props.card.id}`"
          role="tooltip"
          class="pointer-events-none absolute left-full top-1/2 -translate-y-1/2 ml-2 z-20 whitespace-nowrap rounded-md bg-gray-900 dark:bg-gray-800 px-2 py-1 text-xs font-medium text-white shadow-md opacity-0 transition-opacity duration-150 group-hover/tooltip:opacity-100 group-focus-visible/tooltip:opacity-100"
        >
          {{ isSelectedRef ? t('dashboard.group.deselect') : t('dashboard.group.select') }}
        </span>
      </button>

      <!-- Group here button (always visible on mobile when eligible, hover-only on desktop) -->
      <button
        v-if="showGroupHere"
        class="group/tooltip relative focus:outline-hidden rounded-full p-0.5 items-center justify-center transition-colors mt-0.5 flex md:hidden md:group-hover:flex text-gray-300 dark:text-gray-500 hover:text-sky-500 dark:hover:text-sky-400 hover:bg-sky-100/60 dark:hover:bg-sky-950/60"
        :class="[props.locked ? 'cursor-default' : 'cursor-pointer']"
        :aria-label="t('dashboard.group.create')"
        :aria-describedby="`card-group-here-tooltip-${props.card.id}`"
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
          :id="`card-group-here-tooltip-${props.card.id}`"
          role="tooltip"
          class="pointer-events-none absolute left-full top-1/2 -translate-y-1/2 ml-2 z-20 whitespace-nowrap rounded-md bg-gray-900 dark:bg-gray-800 px-2 py-1 text-xs font-medium text-white shadow-md opacity-0 transition-opacity duration-150 group-hover/tooltip:opacity-100 group-focus-visible/tooltip:opacity-100"
        >
          {{ t('dashboard.group.create') }}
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
        @click="pin"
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

    <div class="text-gray-500 pb-2 dark:text-white" :class="{ 'blur-xs': mask && !card.mine }">
      <article
        class="min-h-4 text-center wrap-break-word focus:outline-hidden"
        :class="[
          editing ? 'cursor-auto' : card.mine && !locked ? 'cursor-pointer' : 'cursor-default',
        ]"
        :contenteditable="editing && card.mine && !(locked && editing)"
        @click="edit"
        @blur="save"
        @keydown.enter="saveOnEnter"
        @keydown="onKeyDown"
        @input="onInput"
      >
        {{ content }}
      </article>
    </div>

    <div class="flex items-center text-gray-500 pt-2">
      <!-- Like button and count display -->
      <!-- <div class="flex mr-1">
                <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" stroke-width="1.5"
                    stroke="currentColor" class="w-6 h-6 cursor-pointer"
                    :class="{ 'text-blue-500 dark:text-white': card.liked }" @click="toggleLike">
                    <path stroke-linecap="round" stroke-linejoin="round"
                        d="M6.633 10.5c.806 0 1.533-.446 2.031-1.08a9.041 9.041 0 012.861-2.4c.723-.384 1.35-.956 1.653-1.715a4.498 4.498 0 00.322-1.672V3a.75.75 0 01.75-.75A2.25 2.25 0 0116.5 4.5c0 1.152-.26 2.243-.723 3.218-.266.558.107 1.282.725 1.282h3.126c1.026 0 1.945.694 2.054 1.715.045.422.068.85.068 1.285a11.95 11.95 0 01-2.649 7.521c-.388.482-.987.729-1.605.729H13.48c-.483 0-.964-.078-1.423-.23l-3.114-1.04a4.501 4.501 0 00-1.423-.23H5.904M14.25 9h2.25M5.904 18.75c.083.205.173.405.27.602.197.4-.078.898-.523.898h-.908c-.889 0-1.713-.518-1.972-1.368a12 12 0 01-.521-3.507c0-1.553.295-3.036.831-4.398C3.387 10.203 4.167 9.75 5 9.75h1.053c.472 0 .745.556.5.96a8.958 8.958 0 00-1.302 4.665c0 1.194.232 2.333.654 3.375z" />
                </svg>
                <span class="cursor-default dark:text-gray-200" :class="{ 'invisible': card.likes == '0' }">{{
                    card.likes }}</span>
            </div> -->
      <div class="relative inline-flex mr-1 min-w-0 shrink" @click="toggleLike">
        <svg
          xmlns="http://www.w3.org/2000/svg"
          fill="none"
          viewBox="0 0 24 24"
          stroke-width="1.5"
          stroke="currentColor"
          class="w-6 h-6 cursor-pointer"
          :class="{ 'text-blue-500 dark:text-white': card.liked }"
        >
          <path
            stroke-linecap="round"
            stroke-linejoin="round"
            d="M6.633 10.5c.806 0 1.533-.446 2.031-1.08a9.041 9.041 0 012.861-2.4c.723-.384 1.35-.956 1.653-1.715a4.498 4.498 0 00.322-1.672V3a.75.75 0 01.75-.75A2.25 2.25 0 0116.5 4.5c0 1.152-.26 2.243-.723 3.218-.266.558.107 1.282.725 1.282h3.126c1.026 0 1.945.694 2.054 1.715.045.422.068.85.068 1.285a11.95 11.95 0 01-2.649 7.521c-.388.482-.987.729-1.605.729H13.48c-.483 0-.964-.078-1.423-.23l-3.114-1.04a4.501 4.501 0 00-1.423-.23H5.904M14.25 9h2.25M5.904 18.75c.083.205.173.405.27.602.197.4-.078.898-.523.898h-.908c-.889 0-1.713-.518-1.972-1.368a12 12 0 01-.521-3.507c0-1.553.295-3.036.831-4.398C3.387 10.203 4.167 9.75 5 9.75h1.053c.472 0 .745.556.5.96a8.958 8.958 0 00-1.302 4.665c0 1.194.232 2.333.654 3.375z"
          ></path>
        </svg>
        <span
          :class="{ invisible: totalLikes == 0 }"
          class="absolute -top-0.5 -left-1.5 cursor-default bg-red-400 text-white text-xs rounded-full w-4 h-4 flex items-center justify-center select-none"
        >
          {{ totalLikes }}
        </span>
      </div>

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
          :class="{ invisible: comments?.length == 0 }"
          class="absolute -top-0.5 -left-1.5 cursor-default bg-sky-500 text-white text-xs rounded-full w-4 h-4 flex items-center justify-center select-none"
        >
          {{ (comments?.length ?? 0) > 9 ? '9+' : comments?.length }}
        </span>
      </div>

      <!-- Delete button -->
      <svg
        xmlns="http://www.w3.org/2000/svg"
        fill="none"
        viewBox="0 0 24 24"
        stroke-width="1.5"
        stroke="currentColor"
        class="w-6 h-6 cursor-pointer dark:text-gray-200 mr-1"
        :class="{ invisible: !manageable }"
        @click="remove"
      >
        <path
          stroke-linecap="round"
          stroke-linejoin="round"
          d="M14.74 9l-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 01-2.244 2.077H8.084a2.25 2.25 0 01-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 00-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 013.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 00-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 00-7.5 0"
        />
      </svg>
      <!-- Change category button -->
      <div class="relative" :class="{ invisible: !manageable || otherCategories.length == 0 }">
        <Menu as="div" class="relative z-50 text-left flex justify-center items-center">
          <MenuButton>
            <svg
              xmlns="http://www.w3.org/2000/svg"
              fill="none"
              viewBox="0 0 24 24"
              stroke-width="1.5"
              stroke="currentColor"
              class="w-6 h-6 cursor-pointer dark:text-gray-200"
              :class="{ invisible: !manageable }"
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
                  @click="changeCategory(otherCategory.id, props.card.cat)"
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

      <Avatar
        v-if="!card.anon"
        :name="card.nickname"
        class="ml-auto w-6 h-6 cursor-pointer"
        @click="emit('avatarClicked', { byxid: card.byxid, nickname: card.nickname })"
      />
      <div
        v-else
        class="inline-flex items-center justify-center overflow-hidden rounded-full bg-gray-300 dark:bg-white/30 text-gray-600 dark:text-white ml-auto w-6 h-6 cursor-pointer"
        :title="t('common.anonymous')"
        @click="emit('avatarClicked', { byxid: card.byxid, nickname: card.nickname })"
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

    <!-- Offline likes control panel (with Comments panel toggler) -->
    <div
      v-if="props.canManage && props.showOfflineLikesPanel"
      class="flex items-center relative text-gray-500"
    >
      <Popover class="relative inline-flex min-w-0 shrink">
        <PopoverButton
          v-slot="{ open }"
          class="focus:outline-hidden group/offlinelikes w-6 h-3 flex items-center justify-center cursor-pointer"
        >
          <!-- Chevron Arrow -->
          <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 2 16 12"
            fill="currentColor"
            class="w-6 h-3 transform transition-transform duration-100 group-hover/offlinelikes:text-gray-400"
            :class="{ 'rotate-180': open, 'text-yellow-500': hasOfflineLikes }"
          >
            <path
              fill-rule="evenodd"
              d="M7.47 12.78a.75.75 0 0 0 1.06 0l3.25-3.25a.75.75 0 0 0-1.06-1.06L8 11.19 5.28 8.47a.75.75 0 0 0-1.06 1.06l3.25 3.25ZM4.22 4.53l3.25 3.25a.75.75 0 0 0 1.06 0l3.25-3.25a.75.75 0 0 0-1.06-1.06L8 6.19 5.28 3.47a.75.75 0 0 0-1.06 1.06Z"
              clip-rule="evenodd"
            />
          </svg>
        </PopoverButton>

        <transition
          enter-active-class="transition duration-100 ease-out"
          enter-from-class="transform scale-95 opacity-0"
          enter-to-class="transform scale-100 opacity-100"
          leave-active-class="transition duration-75 ease-in"
          leave-from-class="transform scale-100 opacity-100"
          leave-to-class="transform scale-95 opacity-0"
        >
          <PopoverPanel
            v-slot="{ close }"
            class="absolute top-full mt-1 left-0 z-50 bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-600 rounded-lg p-2 pb-1 shadow-xl flex flex-col items-center"
          >
            <!-- Controls -->
            <div class="flex items-center">
              <!-- Reduce offline count -->
              <div class="relative mr-2">
                <button
                  :disabled="offlineLikeCount == 0 || props.locked"
                  class="w-6 h-6 rounded bg-gray-100 dark:bg-gray-700 hover:bg-gray-200 dark:hover:bg-gray-600 flex items-center justify-center text-gray-700 dark:text-gray-200 font-bold focus:outline-hidden text-sm cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed"
                  @click="decrementOfflineLikes"
                >
                  -
                </button>
                <span
                  v-if="isMinusActive"
                  class="absolute -top-1 -left-0.75 flex h-2 w-2 rounded-full bg-red-400 shadow-md"
                >
                </span>
              </div>

              <!-- Offline likes -->
              <div class="flex items-center mr-2 select-none">
                <div class="relative inline-flex min-w-0 shrink">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke-width="1.5"
                    stroke="currentColor"
                    class="w-6 h-6"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M6.633 10.5c.806 0 1.533-.446 2.031-1.08a9.041 9.041 0 012.861-2.4c.723-.384 1.35-.956 1.653-1.715a4.498 4.498 0 00.322-1.672V3a.75.75 0 01.75-.75A2.25 2.25 0 0116.5 4.5c0 1.152-.26 2.243-.723 3.218-.266.558.107 1.282.725 1.282h3.126c1.026 0 1.945.694 2.054 1.715.045.422.068.85.068 1.285a11.95 11.95 0 01-2.649 7.521c-.388.482-.987.729-1.605.729H13.48c-.483 0-.964-.078-1.423-.23l-3.114-1.04a4.501 4.501 0 00-1.423-.23H5.904M14.25 9h2.25M5.904 18.75c.083.205.173.405.27.602.197.4-.078.898-.523.898h-.908c-.889 0-1.713-.518-1.972-1.368a12 12 0 01-.521-3.507c0-1.553.295-3.036.831-4.398C3.387 10.203 4.167 9.75 5 9.75h1.053c.472 0 .745.556.5.96a8.958 8.958 0 00-1.302 4.665c0 1.194.232 2.333.654 3.375z"
                    ></path>
                  </svg>
                  <span
                    :class="{ invisible: props.card.offline_likes == 0 }"
                    class="absolute -top-0.5 -left-1.5 cursor-default bg-yellow-500 text-white text-xs rounded-full w-4 h-4 flex items-center justify-center select-none"
                  >
                    {{ props.card.offline_likes }}
                  </span>
                </div>
              </div>

              <!-- Increase offline count -->
              <div class="relative mr-3">
                <button
                  :disabled="isIncrementDisabled"
                  class="w-6 h-6 rounded bg-gray-100 dark:bg-gray-700 hover:bg-gray-200 dark:hover:bg-gray-600 flex items-center justify-center text-gray-700 dark:text-gray-200 font-bold focus:outline-hidden text-sm cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed"
                  @click="incrementOfflineLikes"
                >
                  +
                </button>
                <span
                  v-if="isPlusActive"
                  class="absolute -top-1 -right-0.5 flex h-2 w-2 rounded-full bg-emerald-400 shadow-md"
                >
                </span>
              </div>

              <!-- Divider -->
              <div class="w-px h-6 bg-gray-200 dark:bg-gray-600"></div>

              <!-- Erase all offline count -->
              <button
                v-if="hasOfflineLikes"
                :disabled="props.locked"
                class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-200 focus:outline-hidden cursor-pointer ml-1 disabled:opacity-40 disabled:cursor-not-allowed"
                @click="eraseAllOfflineLikes"
              >
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  viewBox="0 0 20 20"
                  fill="currentColor"
                  class="w-5 h-5"
                >
                  <path
                    fill-rule="evenodd"
                    d="M8.75 1A2.75 2.75 0 0 0 6 3.75v.443c-.795.077-1.584.176-2.365.298a.75.75 0 1 0 .23 1.482l.149-.022.841 10.518A2.75 2.75 0 0 0 7.596 19h4.807a2.75 2.75 0 0 0 2.742-2.53l.841-10.52.149.023a.75.75 0 0 0 .23-1.482A41.03 41.03 0 0 0 14 4.193V3.75A2.75 2.75 0 0 0 11.25 1h-2.5ZM10 4c.84 0 1.673.025 2.5.075V3.75c0-.69-.56-1.25-1.25-1.25h-2.5c-.69 0-1.25.56-1.25 1.25v.325C8.327 4.025 9.16 4 10 4ZM8.58 7.72a.75.75 0 0 0-1.5.06l.3 7.5a.75.75 0 1 0 1.5-.06l-.3-7.5Zm4.34.06a.75.75 0 1 0-1.5-.06l-.3 7.5a.75.75 0 1 0 1.5.06l.3-7.5Z"
                    clip-rule="evenodd"
                  />
                </svg>
              </button>

              <!-- Close offline like panel -->
              <button
                class="ml-1 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200 focus:outline-hidden cursor-pointer"
                @click="close()"
              >
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  fill="none"
                  viewBox="0 0 24 24"
                  stroke-width="2"
                  stroke="currentColor"
                  class="w-5 h-5"
                >
                  <path stroke-linecap="round" stroke-linejoin="round" d="M6 18 18 6M6 6l12 12" />
                </svg>
              </button>
            </div>

            <!-- Footer text -->
            <span
              class="mt-1 text-center text-[9px] font-semibold uppercase tracking-wider text-gray-400 select-none"
            >
              {{ t('dashboard.offlineLikes.text') }}
            </span>
          </PopoverPanel>
        </transition>
      </Popover>

      <!-- Toggle comments section -->
      <button
        type="button"
        class="focus:outline-hidden group/comments ml-2 w-6 h-3 flex items-center justify-center cursor-pointer"
        @click="toggleComments"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 2 16 12"
          fill="currentColor"
          class="w-6 h-3 transform transition-transform duration-100 group-hover/comments:text-gray-400"
          :class="{ 'rotate-180': showComments, 'text-sky-500': (comments?.length ?? 0) > 0 }"
        >
          <path
            fill-rule="evenodd"
            d="M7.47 12.78a.75.75 0 0 0 1.06 0l3.25-3.25a.75.75 0 0 0-1.06-1.06L8 11.19 5.28 8.47a.75.75 0 0 0-1.06 1.06l3.25 3.25ZM4.22 4.53l3.25 3.25a.75.75 0 0 0 1.06 0l3.25-3.25a.75.75 0 0 0-1.06-1.06L8 6.19 5.28 3.47a.75.75 0 0 0-1.06 1.06Z"
            clip-rule="evenodd"
          />
        </svg>
      </button>
    </div>

    <!-- Comments panel -->
    <div v-if="showComments" class="border-t border-gray-200 mt-2 pt-2 space-y-2">
      <NewComment
        v-if="!props.locked"
        :parent-id="props.card.id"
        :category="props.card.cat"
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
    <!-- Comments panel -->
  </div>
</template>
