<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, onUnmounted, ref } from 'vue'
import Avatar from './Avatar.vue'
import Card from './Card.vue'
import Group from './Group.vue'
import Category from './Category.vue'
import NewAnonymousCard from './NewAnonymousCard.vue'
import NewCard from './NewCard.vue'
import { useRoute } from 'vue-router'
import {
  EventRequest,
  RegisterEvent,
  RegisterResponse,
  MessageResponse,
  UserClosingResponse,
  toSocketResponse,
  SaveMessageEvent,
  DeleteMessageEvent,
  DeleteMessageResponse,
  LikeMessageEvent,
  LikeMessageResponse,
  PinEvent,
  PinResponse,
  TimerResponse,
  TimerEvent,
  CategoryChangeEvent,
  CategoryChangeResponse,
  DeleteAllEvent,
  ColumnsChangeEvent,
  ColumnsChangeResponse,
  UserJoiningResponse,
  TypedEvent,
  TypedResponse,
  SettingsEvent,
  SettingsResponse,
  GroupEvent,
  GroupResponse,
} from '../models/Requests'
import TransferOwnershipModal from './TransferOwnershipModal.vue'
import { OnlineUser } from '../models/OnlineUser'
import { DraftMessage } from '../models/DraftMessage'
import { LikeMessage } from '../models/LikeMessage'
// import { jsPDF } from 'jspdf';
// import autoTable from 'jspdf-autotable';
import {
  Dialog,
  DialogPanel,
  DialogTitle,
  Popover,
  PopoverButton,
  PopoverPanel,
  Switch,
} from '@headlessui/vue'
import CountdownTimer from './CountdownTimer.vue'
import TimerPanel from './TimerPanel.vue'
import {
  areBoardColumnsVisuallySame,
  exceedsEventRequestMaxSize,
  formatDate,
  logMessage,
} from '../utils'
import { toast } from 'vue-sonner'
import DarkModeToggle from './DarkModeToggle.vue'
import { BoardColumn } from '../models/BoardColumn'
import { CategoryChangeMessage } from '../models/CategoryChangeMessage'
import { useI18n } from 'vue-i18n'
import { AvailableLocales, useLanguage } from '../composables/useLanguage'
import CategoryEditor from './CategoryEditor.vue'
import { CategoryDefinition } from '../models/CategoryDefinition'
import { defaultCategories } from '../constants/defaultCategories'
import { env } from '../env'
import AvatarActivity from './AvatarActivity.vue'
import { encodeQR } from 'qr'
import {
  OFFLINE_LIKES_PANEL_ENABLED,
  TYPING_ACTIVITY_AUTO_DISABLE_AFTER_COUNT,
  TYPING_ACTIVITY_DISPLAY_TIMEOUT_MS,
  TYPING_ACTIVITY_ENABLED,
  APP_VERSION,
} from '../utils/appConfig'
import router from '../router'

const { locale, setLocale, languageOptions } = useLanguage()
const { t } = useI18n()
const isMasked = ref(true)
const isOwner = ref(false)
const isBoardCreator = ref(false)
const isLocked = ref(false)
const timerExpiresInSeconds = ref(0)
const newCardCategory = ref('')
const newAnonymousCardCategory = ref('')
const route = useRoute()
const board = Array.isArray(route.params.board) ? route.params.board[0] : route.params.board
// Todo: Find a way of passing this from route..meta?
const user = localStorage.getItem('user') || ''
const nickname = localStorage.getItem('nickname') || ''
const xid = ref('')
const isConnected = ref(false)
const boardName = ref('')
const boardTeam = ref('')
const boardCreatedAtUtcSeconds = ref(0)
const shareLink = `${window.location.href}/join`
const qrCodeDataUri = computed(
  () => `data:image/svg+xml;base64,${btoa(encodeQR(shareLink, 'svg'))}`
)
const isSpotlightOn = ref(false)
const spotlightFor = ref<{ byxid: string; nickname: string } | null>(null)
const boardExpiryLocalTime = ref('')
const isBoardNotFoundDialogOpen = ref(false)
let socket: WebSocket

const cards = ref<MessageResponse[]>([]) // Todo: Rework models
const commentsMap = ref(new Map<string, MessageResponse[]>()) // map of messageId -> [comments]
const pinnedMessageIds = ref<Set<string>>(new Set())
const pinnedGroupIds = ref<Set<string>>(new Set())
const selectedCardIds = ref<Set<string>>(new Set())

const groups = ref<GroupResponse[]>([])

type ColumnItem =
  | { kind: 'card'; key: string; card: MessageResponse }
  | { kind: 'group'; key: string; group: GroupResponse; messages: MessageResponse[] }

const groupMessages = (group: GroupResponse) =>
  group.msgIds
    .map(messageId => cards.value.find(card => card.id === messageId))
    .filter((card): card is MessageResponse => card !== undefined)

const groupComments = (group: GroupResponse) =>
  groupMessages(group).flatMap(card => commentsMap.value.get(card.id) || [])

const groupedCardIds = computed(() => {
  const ids = new Set<string>()
  groups.value.forEach(group => group.msgIds.forEach(id => ids.add(id)))
  return ids
})

const getItemLikesCount = (item: ColumnItem): number =>
  item.kind === 'card'
    ? item.card.likes + item.card.offline_likes
    : item.messages.reduce((sum, msg) => sum + msg.likes + msg.offline_likes, 0)

const getItemCommentsCount = (item: ColumnItem): number =>
  item.kind === 'card'
    ? (commentsMap.value.get(item.card.id)?.length ?? 0)
    : item.messages.reduce((sum, msg) => sum + (commentsMap.value.get(msg.id)?.length ?? 0), 0)

const isItemPinned = (item: ColumnItem): boolean =>
  item.kind === 'card'
    ? pinnedMessageIds.value.has(item.card.id)
    : pinnedGroupIds.value.has(item.group.id)

const columnItems = (columnId: string): ColumnItem[] => {
  // Keep the existing card sorting rules (including pinned cards first) when
  // rendering cards alongside groups.
  const items: ColumnItem[] = filterCards(columnId)
    .filter(card => !groupedCardIds.value.has(card.id))
    .map(card => ({ kind: 'card', key: `card-${card.id}`, card }))

  const groupsForColumn = groups.value
    .filter(group => group.cat === columnId)
    .map(group => ({ group, messages: groupMessages(group) }))
    .filter(({ messages }) => messages.length > 0)
    .sort((a, b) => a.group.pos - b.group.pos)

  for (const { group, messages } of groupsForColumn) {
    items.splice(Math.min(group.pos, items.length), 0, {
      kind: 'group',
      key: `group-${group.id}`,
      group,
      messages,
    })
  }

  // Cards and groups have separate pin state, and both participate in active sort.
  return items.sort((a, b) => {
    const aPinned = isItemPinned(a) ? 1 : 0
    const bPinned = isItemPinned(b) ? 1 : 0
    if (aPinned !== bPinned) {
      return bPinned - aPinned
    }

    if (activeSort.value === 'likes') {
      return getItemLikesCount(b) - getItemLikesCount(a)
    }
    if (activeSort.value === 'comments') {
      return getItemCommentsCount(b) - getItemCommentsCount(a)
    }

    return 0
  })
}
const columns = ref<BoardColumn[]>([])
const onlineUsers = ref<OnlineUser[]>([])

const leftSidebarContentRef = ref<HTMLElement | null>(null)
const isLeftSidebarSticky = ref(true)
let leftSidebarObserver: ResizeObserver | null = null

const rightSidebarContentRef = ref<HTMLElement | null>(null)
const isRightSidebarSticky = ref(true)
let rightSidebarObserver: ResizeObserver | null = null

const updateSidebarSticky = (
  contentRef: typeof leftSidebarContentRef,
  stickyFlag: typeof isLeftSidebarSticky
) => {
  if (contentRef.value) {
    stickyFlag.value = contentRef.value.scrollHeight <= window.innerHeight
  }
}

const updateLeftSidebarSticky = () =>
  updateSidebarSticky(leftSidebarContentRef, isLeftSidebarSticky)
const updateRightSidebarSticky = () =>
  updateSidebarSticky(rightSidebarContentRef, isRightSidebarSticky)

const isShareDialogOpen = ref(false)
const setIsShareDialogOpen = (value: boolean) => {
  isShareDialogOpen.value = value
}

const isTimerDialogOpen = ref(false)
const setIsTimerDialogOpen = (value: boolean) => {
  isTimerDialogOpen.value = value
}

const isTimerCountdownInProgress = ref(false)
const onCountdownProgressUpdate = (value: boolean) => {
  isTimerCountdownInProgress.value = value
}

const isDeleteAllDialogOpen = ref(false)
const setIsDeleteAllDialogOpen = (value: boolean) => {
  isDeleteAllDialogOpen.value = value
}

const isDeleteGroupDialogOpen = ref(false)
const pendingDeleteGroupId = ref<string | null>(null)
const setIsDeleteGroupDialogOpen = (value: boolean) => {
  isDeleteGroupDialogOpen.value = value
  if (!value) {
    pendingDeleteGroupId.value = null
  }
}

const isDeleteCardDialogOpen = ref(false)
const pendingDeleteCard = ref<{ cardId: string; groupId?: string } | null>(null)
const setIsDeleteCardDialogOpen = (value: boolean) => {
  isDeleteCardDialogOpen.value = value
  if (!value) {
    pendingDeleteCard.value = null
  }
}

const isLanguageDialogOpen = ref(false)
const setIsLanguageDialogOpen = (value: boolean) => {
  isLanguageDialogOpen.value = value
}

const isColumnEditDialogOpen = ref(false)
const setIsColumnEditDialogOpen = (value: boolean) => {
  isColumnEditDialogOpen.value = value
}

const isTransferOwnershipModalOpen = ref(false)
const transferOwnershipSelectedXid = ref('')
const openTransferOwnershipModalForUser = (selectedXid: string) => {
  if (!isOwner.value) return
  transferOwnershipSelectedXid.value = selectedXid
  isTransferOwnershipModalOpen.value = true
}
const openTransferOwnershipModal = () => {
  if (!isOwner.value) return
  transferOwnershipSelectedXid.value = ''
  isTransferOwnershipModalOpen.value = true
}
const onTransferOwnership = (ownerXid: string) => {
  dispatchEvent<SettingsEvent>('set', { ownerXid })
  isTransferOwnershipModalOpen.value = false
}

const isReclaimDialogOpen = ref(false)
const setIsReclaimDialogOpen = (value: boolean) => {
  isReclaimDialogOpen.value = value
}
const openReclaimDialog = () => {
  if (isBoardCreator.value && !isOwner.value) {
    isReclaimDialogOpen.value = true
  }
}
const reclaimBoard = () => {
  dispatchEvent<SettingsEvent>('set', { ownerXid: xid.value })
  setIsReclaimDialogOpen(false)
}

const isWelcomeDialogOpen = ref(false)
const closeWelcomeDialog = () => {
  isWelcomeDialogOpen.value = false
}
const toggleMaskFromWelcome = (value: boolean) => {
  dispatchEvent<SettingsEvent>('set', { mask: value })
}

const onOneMinuteLeftWarning = () => {
  toast.info(t('dashboard.timer.oneMinuteLeft'))
}

const onCountdownCompleted = () => {
  toast.error(t('dashboard.timer.timeCompleted'), { duration: 4000 })
}

const onLanguageSelect = (localeCode: AvailableLocales) => {
  setLocale(localeCode)
  setIsLanguageDialogOpen(false)
}

const getInitialSort = (): 'likes' | 'comments' | 'none' => {
  const saved = sessionStorage.getItem('quickretro_sort_by')
  return saved === 'likes' || saved === 'comments' ? saved : 'none'
}
const activeSort = ref<'likes' | 'comments' | 'none'>(getInitialSort())

const setSort = (sortType: 'likes' | 'comments' | 'none') => {
  activeSort.value = sortType
  sessionStorage.setItem('quickretro_sort_by', sortType)
}

// Circular state rotater for the primary filter button
const cycleSortOrder = () => {
  if (activeSort.value === 'none') {
    setSort('likes')
  } else if (activeSort.value === 'likes') {
    setSort('comments')
  } else {
    setSort('none')
  }
}

const toggleSortByLikes = () => {
  if (activeSort.value === 'likes') {
    setSort('none')
  } else {
    setSort('likes')
  }
}

const toggleSortByComments = () => {
  if (activeSort.value === 'comments') {
    setSort('none')
  } else {
    setSort('comments')
  }
}

const hasLikedCards = computed(() => {
  return cards.value.some(card => card.likes + card.offline_likes > 0)
})

const hasCommentedCards = computed(() => {
  for (const comments of commentsMap.value.values()) {
    if (comments && comments.length > 0) {
      return true
    }
  }
  return false
})

const filterCards = (category: string) => {
  const filtered = cards.value.filter(c => c.cat.toLowerCase() === category.toLowerCase())
  filtered.sort((a, b) => {
    // Pinned status (pinned cards at the top)
    const aPinned = pinnedMessageIds.value.has(a.id) ? 1 : 0
    const bPinned = pinnedMessageIds.value.has(b.id) ? 1 : 0
    if (aPinned !== bPinned) {
      return bPinned - aPinned
    }

    // Active Sort
    if (activeSort.value === 'likes') {
      const aCount = a.likes + a.offline_likes
      const bCount = b.likes + b.offline_likes
      return bCount - aCount
    } else if (activeSort.value === 'comments') {
      const aCount = commentsMap.value.get(a.id)?.length ?? 0
      const bCount = commentsMap.value.get(b.id)?.length ?? 0
      return bCount - aCount
    }

    // Keep original insertion/creation order
    return 0
  })
  return filtered
}

const filterComments = (messageId: string): MessageResponse[] => {
  return commentsMap.value.get(messageId) || []
}

const getCommentIds = (messageId: string): string[] => {
  return commentsMap.value.get(messageId)?.map(c => c.id) ?? []
}

// Shared helper for calculating popover vertical positioning
const updatePopoverPosition = (
  buttonEl: HTMLElement | null,
  styleRef: typeof filterPopoverPanelStyle,
  offset: number
) => {
  if (buttonEl) {
    const rect = buttonEl.getBoundingClientRect()

    let topPosition = rect.top
    if (!isLeftSidebarSticky.value) {
      // When absolute, add the current scroll distance so it anchors
      // accurately to its parent container rather than the viewport tracking
      topPosition += window.scrollY
    }

    styleRef.value = {
      top: `${topPosition + offset}px`,
    }
  }
}

// Hack for filter popover horizontal positioning
const filterButtonRef = ref<HTMLElement | null>(null)
const filterPopoverPanelStyle = ref({ top: '0px' })
const calcFilterPopoverPosition = () => {
  updatePopoverPosition(filterButtonRef.value, filterPopoverPanelStyle, -8)
}

// Hack for settings popover horizontal positioning
const settingsButtonRef = ref<HTMLElement | null>(null)
const settingsPopoverPanelStyle = ref({ top: '0px' })
const calcSettingsPopoverPosition = () => {
  updatePopoverPosition(settingsButtonRef.value, settingsPopoverPanelStyle, 20)
}

// Check if sessionStorage key exists
const cachedOfflineLikes = sessionStorage.getItem('offlineLikesPanel')
// Fallback to OFFLINE_LIKES_PANEL_ENABLED if key isn't present
const showOfflineLikesPanel = ref<boolean>(
  cachedOfflineLikes !== null ? cachedOfflineLikes === 'true' : OFFLINE_LIKES_PANEL_ENABLED
)
const toggleOfflineLikesPanel = () => {
  showOfflineLikesPanel.value = !showOfflineLikesPanel.value
  sessionStorage.setItem('offlineLikesPanel', showOfflineLikesPanel.value.toString())
}

const cachedAnonymousComment = sessionStorage.getItem('anonymousComment')
const anonymousComment = ref<boolean>(cachedAnonymousComment === 'true')
const toggleAnonymousComment = () => {
  anonymousComment.value = !anonymousComment.value
  sessionStorage.setItem('anonymousComment', anonymousComment.value.toString())
}

const onOfflineLikesChanged = (msgId: string, newValue: number) => {
  if (isOwner.value) {
    dispatchEvent<LikeMessageEvent>('like', { msgId, like: false, offline_likes: newValue })
  }
}

const add = (category: string, anonymous: boolean) => {
  if (isLocked.value) {
    toast.warning(t('dashboard.lock.message'))
    logMessage('Locked! Cannot add.')
    return
  }
  if (!anonymous) {
    // Unmounts NewAnonymousCard and mounts NewCard, and vice-versa
    newAnonymousCardCategory.value = ''
    newCardCategory.value = category
  } else {
    newCardCategory.value = ''
    newAnonymousCardCategory.value = category
  }
}

interface UserCardStats {
  count: number
  nickname: string
}

const cardsStats = computed<Record<string, UserCardStats>>(() => {
  const result: Record<string, UserCardStats> = {}
  for (const card of cards.value) {
    if (!result[card.byxid]) {
      result[card.byxid] = { count: 0, nickname: card.nickname }
    }
    result[card.byxid].count += 1
  }
  return result
})

const myCardsCount = computed(() => {
  return cardsStats.value[xid.value]?.count ?? 0
})

const allOtherUsers = computed(() => {
  return onlineUsers.value.filter(u => u.xid !== xid.value)
})

const onlineUsersCardsStats = computed(() => {
  return onlineUsers.value
    .filter(u => u.active)
    .map(user => ({
      nickname: user.nickname,
      cardsCount: cardsStats.value[user.xid]?.count || 0,
      xid: user.xid,
      isOwner: user.isOwner,
    }))
    .filter(u => u.xid !== xid.value)
})

const inactiveUsersCardsStats = computed(() => {
  return onlineUsers.value
    .filter(u => !u.active)
    .map(user => ({
      nickname: user.nickname,
      cardsCount: cardsStats.value[user.xid]?.count || 0,
      xid: user.xid,
      isOwner: user.isOwner,
    }))
    .filter(u => u.xid !== xid.value)
})

const usersWithCards = computed(() => {
  return Object.entries(cardsStats.value).map(([byxid, info]) => ({
    byxid,
    nickname: info.nickname,
  }))
})

const nextSpotlight = () => {
  const users = usersWithCards.value
  if (users.length === 0) return
  const currentIndex = users.findIndex(u => u.byxid === spotlightFor.value?.byxid)
  // If spotlightFor is not in the list (currentIndex = -1), start from the first item
  const nextIndex = currentIndex === -1 ? 0 : (currentIndex + 1) % users.length
  spotlightFor.value = users[nextIndex]
}

const prevSpotlight = () => {
  const users = usersWithCards.value
  if (users.length === 0) return
  const currentIndex = users.findIndex(u => u.byxid === spotlightFor.value?.byxid)
  // If spotlightFor is not in the list, start from the last item
  const prevIndex =
    currentIndex === -1 ? users.length - 1 : (currentIndex - 1 + users.length) % users.length
  spotlightFor.value = users[prevIndex]
}

const columnWidthClass = computed(() => {
  switch (columns.value.length) {
    case 4:
      return 'w-1/4'
    case 5:
      return 'w-1/5'
    default:
      return 'w-1/3'
  }
})

const openSpotlight = () => {
  if (usersWithCards.value.length === 0) {
    closeSpotlight()
    toast.info(t('dashboard.spotlight.noCardsToFocus'))
    return
  }
  spotlightFor.value = usersWithCards.value[0]
  isSpotlightOn.value = !isSpotlightOn.value
}

const closeSpotlight = () => {
  isSpotlightOn.value = false
  spotlightFor.value = null
}

const showSpotlightFor = (user: { byxid: string; nickname: string }) => {
  spotlightFor.value = user
  isSpotlightOn.value = true
}

const notifyForLostMessages = ({
  dueToLock = false,
  dueToColumnChange = false,
}: {
  dueToLock?: boolean
  dueToColumnChange?: boolean
} = {}) => {
  if (dueToLock) {
    toast.error(t('dashboard.lock.discardChanges'))
  }

  if (dueToColumnChange) {
    toast.error(t('dashboard.columns.discardNewMessages'))
  }
}

const newCardCreationInProgress = computed(() => {
  return newCardCategory.value.trim() !== '' || newAnonymousCardCategory.value.trim() !== ''
})

const clearNewCards = () => {
  newCardCategory.value = '' //unmount newCard
  newAnonymousCardCategory.value = '' //unmount newAnonymousCard
}

const onAdded = (card: DraftMessage) => {
  logMessage('newcontent received:', card)
  clearNewCards()
  // Only dispatch if the new card's category is an active column
  // This handles the edge-case where the User is typing a new card in a column, and the column is disabled by board owner. The new content is ignored.
  const cardIsInActiveColumn = columns.value.some(col => col.id === card.cat)
  if (!cardIsInActiveColumn) {
    logMessage('newcontent ignored:', card)
    return
  }
  const nicknameToSend = card.anon === true ? '' : nickname
  dispatchEvent<SaveMessageEvent>('msg', {
    id: card.id,
    nickname: nicknameToSend,
    msg: card.msg,
    cat: card.cat,
    anon: card.anon,
    pid: card.pid,
  })
}

const onCommentAdded = (comment: DraftMessage) => {
  logMessage('newcontent received:', comment)
  // Todo: clear the comment field..maybe in the Card component?
  const nicknameToSend = comment.anon === true ? '' : nickname
  dispatchEvent<SaveMessageEvent>('msg', {
    id: comment.id,
    nickname: nicknameToSend,
    msg: comment.msg,
    cat: comment.cat,
    anon: comment.anon,
    pid: comment.pid,
  })
}

const onInvalidContent = (errorMessage: string) => {
  toast.error(errorMessage)
}

const onCommentInvalidContent = (errorMessage: string) => {
  toast.error(errorMessage)
}

const otherActiveUsersCount = computed(() => onlineUsersCardsStats.value.length)

const typingActivityDispatchAllowed = computed(() => {
  if (!TYPING_ACTIVITY_ENABLED) return false
  if (otherActiveUsersCount.value === 0) return false

  const limit = TYPING_ACTIVITY_AUTO_DISABLE_AFTER_COUNT
  if (limit > 0 && otherActiveUsersCount.value > limit) return false

  return true
})

const onTyping = () => {
  if (!typingActivityDispatchAllowed.value) return

  dispatchEvent<TypedEvent>('t', {})
}

const onDiscard = () => {
  clearNewCards()
}

const onUpdated = (card: DraftMessage) => {
  logMessage('Updated content received:', card)
  const nicknameToSend = card.anon === true ? '' : nickname
  dispatchEvent<SaveMessageEvent>('msg', {
    id: card.id,
    nickname: nicknameToSend,
    msg: card.msg,
    cat: card.cat,
    anon: card.anon,
    pid: card.pid,
  })
}

const onCommentUpdated = (comment: DraftMessage) => {
  logMessage('Updated content received:', comment)
  const nicknameToSend = comment.anon === true ? '' : nickname
  dispatchEvent<SaveMessageEvent>('msg', {
    id: comment.id,
    nickname: nicknameToSend,
    msg: comment.msg,
    cat: comment.cat,
    anon: comment.anon,
    pid: comment.pid,
  })
}

const onDeleted = (cardId: string, groupId?: string) => {
  if (isLocked.value) return
  pendingDeleteCard.value = { cardId, groupId }
  isDeleteCardDialogOpen.value = true
}

const confirmDeleteCard = () => {
  if (isLocked.value || !pendingDeleteCard.value) {
    setIsDeleteCardDialogOpen(false)
    return
  }
  const { cardId, groupId } = pendingDeleteCard.value
  const commentIds = getCommentIds(cardId)
  dispatchEvent<DeleteMessageEvent>('del', { msgId: cardId, commentIds, groupId })
  setIsDeleteCardDialogOpen(false)
}

const onCommentDeleted = (commendId: string) => {
  dispatchEvent<DeleteMessageEvent>('del', { msgId: commendId, commentIds: [] })
}

const onLiked = (likeMessage: LikeMessage) => {
  dispatchEvent<LikeMessageEvent>('like', { msgId: likeMessage.msgId, like: likeMessage.like })
}

const onPinToggled = (itemId: string) => {
  const isGroup = groups.value.some(g => g.id === itemId)
  const isPinned = isGroup ? pinnedGroupIds.value.has(itemId) : pinnedMessageIds.value.has(itemId)
  dispatchEvent<PinEvent>('pin', { itemId, pin: !isPinned })
}

const onSelectToggled = (cardIds: string | string[], isSelected: boolean) => {
  const ids = Array.isArray(cardIds) ? cardIds : [cardIds]
  ids.forEach(cardId => {
    if (isSelected) {
      selectedCardIds.value.add(cardId)
    } else {
      selectedCardIds.value.delete(cardId)
    }
  })
}

type GroupHereTarget = string | { groupId: string; messageIds: string[] }

type DragItem =
  | { kind: 'card'; id: string; messageIds: string[]; cat: string }
  | { kind: 'group'; id: string; messageIds: string[]; cat: string }

const draggingItem = ref<DragItem | null>(null)
const dragTargetKey = ref<string | null>(null)
const dragTargetColumnId = ref<string | null>(null)

const clearDragState = () => {
  draggingItem.value = null
  dragTargetKey.value = null
  dragTargetColumnId.value = null
}

const onItemDragStarted = (item: DragItem) => {
  if (isLocked.value) return
  draggingItem.value = item
  dragTargetKey.value = null
  dragTargetColumnId.value = null
}

const onItemDragEntered = (key: string) => {
  if (!draggingItem.value) return
  dragTargetKey.value = key
}

const onItemDragLeft = (key: string) => {
  if (dragTargetKey.value === key) {
    dragTargetKey.value = null
  }
}

const onColumnDragEntered = (columnId: string) => {
  if (!draggingItem.value) return
  dragTargetColumnId.value = columnId
}

const onColumnDragLeft = (columnId: string) => {
  if (dragTargetColumnId.value === columnId) {
    dragTargetColumnId.value = null
  }
}

const onColumnDropped = (columnId: string) => {
  const source = draggingItem.value
  clearDragState()
  if (!source || isLocked.value || source.cat === columnId) return

  if (source.kind === 'card') {
    onCategoryChanged({
      msgId: source.id,
      newCategoryId: columnId,
      oldCategoryId: source.cat,
    })
  } else {
    onGroupCategoryChanged({
      groupId: source.id,
      newCategoryId: columnId,
    })
  }
}

const groupMessagesWithTarget = (target: GroupHereTarget, sourceMessageIds: string[]) => {
  if (!isOwner.value || isLocked.value) return false

  const isExistingGroup = typeof target !== 'string'
  const targetMessageIds = typeof target === 'string' ? [target] : target.messageIds
  const anchor = cards.value.find(card => card.id === targetMessageIds[0])
  if (!anchor) return false

  const messageIds = [...targetMessageIds, ...sourceMessageIds].filter(
    (id, index, ids) => ids.indexOf(id) === index && cards.value.some(card => card.id === id)
  )
  if (messageIds.length < 2) return false

  const affectedGroupIds = groups.value
    .filter(group => group.msgIds.some(messageId => messageIds.includes(messageId)))
    .map(group => group.id)

  if (isExistingGroup) {
    const payload: GroupEvent = {
      cmd: 'merge',
      id: target.groupId,
      messageIds,
      groupIds: affectedGroupIds,
    }
    if (exceedsEventRequestMaxSize<GroupEvent>('grp', payload)) {
      toast.error(t('dashboard.group.groupExceedsSize'))
      return false
    }
    dispatchEvent<GroupEvent>('grp', payload)
  } else {
    const position = cards.value
      .filter(card => card.cat === anchor.cat)
      .findIndex(card => card.id === anchor.id)
    const payload: GroupEvent = {
      cmd: 'create',
      id: crypto.randomUUID(),
      messageIds,
      groupIds: affectedGroupIds,
      cat: anchor.cat,
      pos: Math.max(0, position),
    }
    if (exceedsEventRequestMaxSize<GroupEvent>('grp', payload)) {
      toast.error(t('dashboard.group.groupExceedsSize'))
      return false
    }
    dispatchEvent<GroupEvent>('grp', payload)
  }
  return true
}

const onGroupHere = (target: GroupHereTarget) => {
  if (groupMessagesWithTarget(target, [...selectedCardIds.value])) {
    selectedCardIds.value.clear()
  }
}

const onItemDropped = (target: GroupHereTarget) => {
  const source = draggingItem.value
  clearDragState()
  if (!source) return

  const isSameCard = typeof target === 'string' && source.kind === 'card' && source.id === target
  const isSameGroup =
    typeof target !== 'string' && source.kind === 'group' && source.id === target.groupId
  if (isSameCard || isSameGroup) return

  const includesSelected = source.messageIds.some(id => selectedCardIds.value.has(id))
  const sourceMessageIds = includesSelected
    ? [...source.messageIds, ...selectedCardIds.value]
    : source.messageIds

  if (groupMessagesWithTarget(target, sourceMessageIds) && includesSelected) {
    selectedCardIds.value.clear()
  }
}

const onUngroup = (groupId: string) => {
  if (!isOwner.value || isLocked.value) return
  dispatchEvent<GroupEvent>('grp', {
    cmd: 'ungroup',
    id: groupId,
  })
}

const openDeleteGroupDialog = (groupId: string) => {
  if (!isOwner.value || isLocked.value) return
  pendingDeleteGroupId.value = groupId
  isDeleteGroupDialogOpen.value = true
}

const confirmDeleteGroup = () => {
  if (!isOwner.value || isLocked.value || !pendingDeleteGroupId.value) {
    setIsDeleteGroupDialogOpen(false)
    return
  }
  dispatchEvent<GroupEvent>('grp', {
    cmd: 'del',
    id: pendingDeleteGroupId.value,
  })
  setIsDeleteGroupDialogOpen(false)
}

const onPopoutGroup = ({ groupId, card }: { groupId: string; card: MessageResponse }) => {
  if (!isOwner.value || isLocked.value) return
  dispatchEvent<GroupEvent>('grp', {
    cmd: 'pop',
    id: groupId,
    msgId: card.id,
  })
}

const onGroupCategoryChanged = ({
  groupId,
  newCategoryId,
}: {
  groupId: string
  newCategoryId: string
}) => {
  if (!isOwner.value || isLocked.value) return
  dispatchEvent<GroupEvent>('grp', {
    cmd: 'catchange',
    id: groupId,
    cat: newCategoryId,
  })
}

const onCategoryChanged = (pyl: CategoryChangeMessage) => {
  const commentIds = getCommentIds(pyl.msgId)
  dispatchEvent<CategoryChangeEvent>('catchng', {
    msgId: pyl.msgId,
    commentIds: commentIds,
    newcat: pyl.newCategoryId,
    oldcat: pyl.oldCategoryId,
  })
}

const mask = () => {
  dispatchEvent<SettingsEvent>('set', { mask: !isMasked.value })
}

const lock = () => {
  dispatchEvent<SettingsEvent>('set', { lock: !isLocked.value })
}

const unlock = () => {
  // only used by "unlock" button in "locked panel"
  dispatchEvent<SettingsEvent>('set', { lock: false })
}

const deleteAll = () => {
  dispatchEvent<DeleteAllEvent>('delall', {})
  setIsDeleteAllDialogOpen(false)
}

const onTimerStart = (expiryDurationInSeconds: number) => {
  dispatchEvent<TimerEvent>('timer', {
    expiryDurationInSeconds: expiryDurationInSeconds,
    stop: false,
  }) // "stop" is ignored
  setIsTimerDialogOpen(false)
}

const onTimerStop = () => {
  dispatchEvent<TimerEvent>('timer', { expiryDurationInSeconds: 0, stop: true }) // "expiryDurationInSeconds" is ignored
  setIsTimerDialogOpen(false)
}

const saveCategoryChanges = () => {
  const enabledCols: BoardColumn[] = mergedCategories.value
    .filter(c => c.enabled === true)
    .map(c => ({
      id: c.id,
      text: c.text.trim() || t(`dashboard.columns.${c.id}`),
      isDefault: c.text === '' || c.text === t(`dashboard.columns.${c.id}`),
      color: c.color,
      pos: c.pos,
    }))

  if (areBoardColumnsVisuallySame(enabledCols, columns.value)) {
    logMessage('Columns unchanged. Not dispatching.')
    return
  }

  if (exceedsEventRequestMaxSize<ColumnsChangeEvent>('colreset', { columns: enabledCols })) {
    toast.error(t('common.contentOverloadError'))
    return
  }

  dispatchEvent<ColumnsChangeEvent>('colreset', { columns: enabledCols })
}

// const getRGBizedColor = (color: string): [number, number, number] => {
//     switch (color) {
//         case "green":
//             return [74, 222, 128]
//         case "red":
//             return [248, 113, 113]
//         case "yellow":
//             return [250, 204, 21]
//         case "fuchsia":
//             return [232, 121, 249]
//         case "orange":
//             return [251, 146, 60]
//         default:
//             return [128, 128, 128]
//     }
// }

// const getHexizedColor = (color: string): string => {
//     const rgb = getRGBizedColor(color);
//     return `#${rgb.map(c =>
//         c.toString(16).padStart(2, '0').toUpperCase()
//     ).join('')}`
// }

const getHexizedColor = (color: string): string => {
  switch (color) {
    case 'green':
      return '#4ADE80'
    case 'red':
      return '#F87171'
    case 'yellow':
      return '#FACC15'
    case 'fuchsia':
      return '#E879F9'
    case 'orange':
      return '#FB923C'
    default:
      return '#808080'
  }
}

const generateDocument = (includeComments = false, includeNames = false) => {
  print(includeComments, includeNames)
}

const cardToJson = (card: MessageResponse, columnText: string) => {
  const cardComments = commentsMap.value.get(card.id) || []
  return {
    column: { id: card.cat, text: columnText },
    content: card.msg,
    user: card.anon ? t(`common.anonymous`) : card.nickname || '',
    likes: card.likes,
    offlineLikes: card.offline_likes,
    comments: cardComments.map(comment => ({
      content: comment.msg,
      user: comment.anon ? t(`common.anonymous`) : comment.nickname || '',
    })),
  }
}

const downloadJson = () => {
  const data = {
    version: 1,
    board: {
      id: board,
      name: boardName.value,
      team: boardTeam.value || '',
      url: `${window.location.origin}/board/${board}`,
      createdDateUtcSeconds: boardCreatedAtUtcSeconds.value,
    },
    messages: columns.value.flatMap(col => {
      const columnText = col.isDefault ? t(`dashboard.columns.${col.id}`) : col.text
      return columnItems(col.id).map(item => {
        if (item.kind === 'group') {
          return { group: true, messages: item.messages.map(card => cardToJson(card, columnText)) }
        }
        return cardToJson(item.card, columnText)
      })
    }),
  }

  const jsonStr = JSON.stringify(data, null, 2)
  const blob = new Blob([jsonStr], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `QuickRetro_${board}.json`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  // URL.revokeObjectURL(url)
  setTimeout(() => URL.revokeObjectURL(url), 100)
}

const print = async (includeComments: boolean, includeNames: boolean) => {
  const printWindow = window.open('', '_blank')
  if (!printWindow) return

  try {
    const { default: useSanitize } = await import('../composables/useSanitize')
    const { sanitize } = useSanitize()

    // Create document structure
    // const doc = printWindow.document
    const html = `
        <html>
            <head>
                <title>QuickRetro</title>
                <style>
                    @media print {
                        @page {
                            margin: 20px;
                            size: A4 portrait;
                        }

                        body {
                            margin: 0;
                            padding: 20px;
                            -webkit-print-color-adjust: exact;
                            print-color-adjust: exact;
                            font-family:
                                Arial,
                                "Noto Sans",
                                "Noto Sans CJK SC",
                                "Hiragino Sans GB",
                                system-ui,
                                -apple-system,
                                BlinkMacSystemFont,
                                "Segoe UI",
                                Roboto,
                                sans-serif;
                        }

                        .print-section {
                            margin: 0;
                            padding: 0;
                            width: 100%;
                        }

                        .print-title {
                            font-size: 1.5rem;
                            font-weight: normal;
                            border-bottom: 1px solid black;
                            margin: 0 0 1rem 0;
                            padding: 0.5rem;
                            page-break-after: avoid;
                        }

                        .print-columns {
                            columns: 1;
                            column-fill: auto;
                            page-break-inside: avoid;
                        }

                        .print-column {
                            page-break-inside: avoid;
                            break-inside: avoid-page;
                            margin-bottom: 1rem;
                        }

                        .print-category {
                            font-weight: bold;
                            padding: 0.25rem;
                            page-break-after: avoid;
                        }

                        .print-card {
                            padding: 0.5rem;
                            page-break-inside: avoid;
                            color: #505050;
                            font-size: 1rem;
                            word-break: break-word;
                            overflow-wrap: anywhere;
                            line-height: 1.4;
                            border-bottom: 1px dashed #e2e8f0;
                        }

                        .print-card:nth-child(even) {
                            background-color: #f3f3f3;
                        }

                        .print-card:nth-child(odd) {
                            background-color: #ffffff;
                        }

                        .print-group {
                            // border-left: 2px solid #94a3b8;
                            padding-left: 0.5rem;
                            margin: 0.35rem 0;
                        }

                        .print-card-content {
                            font-weight: 500;
                        }

                        .print-comments-container {
                            margin-top: 0.25rem;
                            padding-left: 1rem;
                            // border-left: 2px solid #cbd5e1;
                        }

                        .print-comment {
                            font-size: 0.9rem;
                            color: #64748b;
                            margin-top: 0.15rem;
                        }

                        .print-footer {
                            position: fixed;
                            bottom: 0;
                            left: 0;
                            right: 0;
                            font-size: 0.8rem;
                            text-align: center;
                            padding-top: 0.5rem;
                            color: gray;
                        }
                    }
                </style>
            </head>
            <body>
                <div class="print-section">
                <h1 class="print-title">${t('common.board')} - ${sanitize(boardName.value)}</h1>
                <div class="print-columns">
                    ${columns.value
                      .map(
                        col => `
                    <div class="print-column">
                        <div class="print-category" style="background-color:${getHexizedColor(col.color)};color:white">
                            ${col.isDefault ? t(`dashboard.columns.${col.id}`) : sanitize(col.text)}
                        </div>
                        ${columnItems(col.id)
                          .map(item => {
                            // Helper to render a single card to HTML
                            const renderCard = (c: MessageResponse) => {
                              if (!c.msg || c.msg.trim() === '') return ''
                              let textContent = sanitize(c.msg)
                              if (includeNames) {
                                const prefix = c.anon
                                  ? t('common.anonymous')
                                  : sanitize(c.nickname) || t('common.anonymous')
                                textContent = `<strong>${sanitize(prefix)}:</strong> ${textContent}`
                              }
                              let commentsHtml = ''
                              if (includeComments) {
                                const cardComments = commentsMap.value.get(c.id) || []
                                if (cardComments.length > 0) {
                                  const listItems = cardComments
                                    .map(comment => {
                                      let authorPrefix = ''
                                      if (includeNames) {
                                        const name = comment.anon
                                          ? t('common.anonymous')
                                          : sanitize(comment.nickname) || t('common.anonymous')
                                        authorPrefix = `<strong>${sanitize(name)}:</strong> `
                                      }
                                      return `<div class="print-comment">↳ ${authorPrefix}${sanitize(comment.msg)}</div>`
                                    })
                                    .join('')
                                  commentsHtml = `<div class="print-comments-container" style="border-left: 2px solid ${getHexizedColor(col.color)};">${listItems}</div>`
                                }
                              }
                              return `<div class="print-card"><div class="print-card-content">${textContent}</div>${commentsHtml}</div>`
                            }

                            if (item.kind === 'group') {
                              const groupCardsHtml = item.messages
                                .map(renderCard)
                                .filter(Boolean)
                                .join('')
                              if (!groupCardsHtml) return ''
                              return `<div class="print-group" style="border-left: 2px solid ${getHexizedColor(col.color)};">${groupCardsHtml}</div>`
                            }
                            return renderCard(item.card)
                          })
                          .filter(Boolean)
                          .join('')}
                    </div>
                    `
                      )
                      .join('')}
                </div>
                <footer class="print-footer">
                    ${t('dashboard.printFooter')} QuickRetro ( https://quickretro.app )
                </footer>
                </div>
            </body>
        </html>`

    // // Modern parsing method
    // const parser = new DOMParser()
    // const parsedDoc = parser.parseFromString(html, 'text/html')
    // // Clone nodes to new document
    // Array.from(parsedDoc.documentElement.childNodes).forEach(node => {
    //     doc.documentElement.appendChild(doc.importNode(node, true))
    // })
    // // Handle printing
    // const printAndClose = () => {
    //     printWindow.print()
    //     setTimeout(() => printWindow.close(), 500)
    // }
    // if (doc.fonts) {
    //     doc.fonts.ready.then(printAndClose)
    // } else {
    //     printWindow.addEventListener('load', printAndClose)
    // }

    // Write in one synchronous block. Chrome-safe and Firefox-safe
    printWindow.document.open()
    // document.write is required for print reliability
    printWindow.document.write(html)
    printWindow.document.close()
    // Once fully rendered, print
    printWindow.onload = async () => {
      if (printWindow.document.fonts) {
        await printWindow.document.fonts.ready
      }
      printWindow.print()
    }
  } catch (error) {
    console.error('Print failed:', error)
  } finally {
    setTimeout(() => {
      if (printWindow && !printWindow.closed) {
        printWindow.close()
      }
    }, 2000) // Force close after 2s
  }
}

const share = async () => {
  isShareDialogOpen.value = true
  try {
    await navigator.clipboard.writeText(shareLink)
    toast.success(t('dashboard.share.linkCopied'))
  } catch {
    // Silently ignore as user can still copy from the dialog
  }
}

const copyShareLink = async () => {
  try {
    await navigator.clipboard.writeText(shareLink)
    toast.success(t('dashboard.share.linkCopied'))
    setIsShareDialogOpen(false)
  } catch {
    toast.error(t('common.share.linkCopyError'))
  }
}

const openLanguageDialog = () => {
  isLanguageDialogOpen.value = true
}

const openDeleteAllDialog = () => {
  isDeleteAllDialogOpen.value = true
}

const onTimerPresetStart = (mins: number, closeFn: () => void) => {
  dispatchEvent<TimerEvent>('timer', {
    expiryDurationInSeconds: mins * 60,
    stop: false,
  })
  closeFn()
}

const openTimerDialogFromPopover = (closeFn: () => void) => {
  isTimerDialogOpen.value = true
  closeFn()
}

const onTimerStopFromPopover = (closeFn: () => void) => {
  dispatchEvent<TimerEvent>('timer', { expiryDurationInSeconds: 0, stop: true })
  closeFn()
}

const openColumnEditDialog = () => {
  if (!isOwner.value) return
  mergeCategories()
  isColumnEditDialogOpen.value = true
}

// onRegisterResponse is only triggered for user who dispatches 'RegisterEvent'
const onRegisterResponse = (response: RegisterResponse) => {
  xid.value = response.xid
  timerExpiresInSeconds.value = response.timerExpiresInSeconds // This always gets set. Todo: find a better way to sync timer.
  boardExpiryLocalTime.value = formatDate(response.boardExpiryUtcSeconds)
  onlineUsers.value = []
  onlineUsers.value.push(...response.users) // Todo: find a better way

  // // response.mine == true means RegisterResponse is for the current User's RegisterEvent request.
  // // This prevents unnecessarily updating values/pushing messages in the ref for other users RegisterEvents.
  // // RegisterEvent happens just once per user in the beginning i.e. when user loads/reloads the page.
  // if (response.mine) {
  //     boardName.value = response.boardName
  //     isOwner.value = response.isBoardOwner
  //     isMasked.value = response.boardMasking
  //     isLocked.value = response.boardLock
  //     // columns.value = []
  //     // columns.value.push(...response.columns) // Todo: find a better way

  //     // const sortedColumns = response.columns
  //     //     .slice() // create a shallow copy (to avoid mutating response.columns)
  //     //     .sort((a, b) => a.pos - b.pos)
  //     // columns.value.push(...sortedColumns)
  //     columns.value = response.columns
  //         .slice()
  //         .sort((a, b) => a.pos - b.pos)

  //     cards.value = []
  //     cards.value.push(...response.messages)

  //     // Build Map: messageId → comments[]
  //     const map = new Map<string, MessageResponse[]>()
  //     response.comments.forEach(comment => {
  //         if (!map.has(comment.pid)) map.set(comment.pid, [])
  //         map.get(comment.pid)!.push(comment)
  //     })
  //     commentsMap.value = map
  // }
  boardName.value = response.boardName
  boardTeam.value = response.boardTeam
  boardCreatedAtUtcSeconds.value = response.boardCreatedAtUtcSeconds
  isOwner.value = response.isBoardOwner
  isBoardCreator.value = response.isBoardCreator
  isMasked.value = response.boardMasking
  isLocked.value = response.boardLock
  columns.value = response.columns
    .slice() // create a shallow copy (to avoid mutating response.columns)
    .sort((a, b) => a.pos - b.pos)
  pinnedMessageIds.value = new Set(response.pins || [])
  pinnedGroupIds.value = new Set(response.groupPins || [])
  cards.value = []
  cards.value.push(...response.messages)

  // Build Map: messageId → comments[]
  const map = new Map<string, MessageResponse[]>()
  response.comments.forEach(comment => {
    if (!map.has(comment.pid)) map.set(comment.pid, [])
    map.get(comment.pid)!.push(comment)
  })
  commentsMap.value = map
  groups.value = response.groups || []
  selectedCardIds.value.clear()

  // Show welcome popup for newly created board owner
  if (response.isBoardOwner && response.showWelcomePopup) {
    isWelcomeDialogOpen.value = true
  }
}

const onUserJoiningResponse = (response: UserJoiningResponse) => {
  const idx = onlineUsers.value.findIndex(u => u.xid === response.xid)

  if (idx === -1) {
    // User not present, add as active
    onlineUsers.value.push({
      xid: response.xid,
      nickname: response.nickname,
      active: true,
      isOwner: false,
    })
  } else {
    // User exists, mark active and update nickname if changed
    onlineUsers.value[idx].active = true
    if (onlineUsers.value[idx].nickname !== response.nickname) {
      onlineUsers.value[idx].nickname = response.nickname
    }
  }
}

const onUserClosingResponse = (response: UserClosingResponse) => {
  const idx = onlineUsers.value.findIndex(u => u.xid === response.xid)
  if (idx !== -1) {
    onlineUsers.value[idx].active = false
  }
}

const onSettingsResponse = (response: SettingsResponse) => {
  isMasked.value = response.mask
  if (response.lock !== isLocked.value) {
    isLocked.value = response.lock
    if (isLocked.value && newCardCreationInProgress.value) {
      // Board lock received when the user is adding new messages.
      // The message will be forcefully discarded.
      clearNewCards()
      notifyForLostMessages({ dueToLock: true })
    }
  }

  if (response.ownerXid) {
    const becameOwner = !isOwner.value && response.ownerXid === xid.value
    const lostOwnership = isOwner.value && response.ownerXid !== xid.value

    isOwner.value = response.ownerXid === xid.value
    onlineUsers.value.forEach(u => {
      u.isOwner = u.xid === response.ownerXid
    })

    if (becameOwner) {
      toast.success(t('transferOwnership.promotedNotification'))
    } else if (lostOwnership) {
      toast.info(t('transferOwnership.demotedNotification'))
    }
  }
}

const onSaveMessageResponse = (response: MessageResponse) => {
  if (response.pid) {
    // It's a comment — store under its parent message
    const existingComments = commentsMap.value.get(response.pid) || []
    const index = existingComments.findIndex(c => c.id === response.id)

    if (index === -1) {
      // New comment
      commentsMap.value.set(response.pid, [...existingComments, response])
    } else {
      // Update existing comment
      const updated = [...existingComments]
      updated[index] = response
      commentsMap.value.set(response.pid, updated)
    }
  } else {
    // It's a top-level message
    const index = cards.value.findIndex(x => x.id === response.id)
    if (index === -1) {
      cards.value.push(response)
    } else {
      cards.value[index] = response
    }
  }
}

const onDeleteMessageResponse = (response: DeleteMessageResponse) => {
  // Delete message
  let messageIndex = cards.value.findIndex(x => x.id === response.id)
  if (messageIndex !== -1) {
    commentsMap.value.delete(response.id) // remove associated comments
    pinnedMessageIds.value.delete(response.id)
    cards.value.splice(messageIndex, 1)
    if (response.undoGroupIds?.length) {
      const undoIds = new Set(response.undoGroupIds)
      // Deleting the second-last group card also ungroups it on the server,
      // which clears any pin used to represent that group.
      undoIds.forEach(groupId => pinnedGroupIds.value.delete(groupId))
      groups.value = groups.value.filter(group => !undoIds.has(group.id))
    }
    // Re-adjust spotlight
    if (isSpotlightOn.value) {
      const users = usersWithCards.value
      if (users.length === 0) {
        closeSpotlight()
      } else if (!users.some(u => u.byxid === spotlightFor.value?.byxid)) {
        nextSpotlight()
      }
    }
    return // Just return no need to proceed further
  }

  // Delete comment
  for (const [parentId, comments] of commentsMap.value.entries()) {
    const index = comments.findIndex(c => c.id === response.id)
    if (index !== -1) {
      const updated = [...comments]
      updated.splice(index, 1)
      if (updated.length > 0) {
        commentsMap.value.set(parentId, updated)
      } else {
        commentsMap.value.delete(parentId)
      }
      return
    }
  }
}

const onGroupResponse = (response: GroupResponse) => {
  // Todo: Refactor. response.cmd is only used for 'del' command for now.
  if (response.cmd === 'del') {
    const targetGroup = groups.value.find(group => group.id === response.id)
    const deletedMessageIds = new Set<string>([
      ...(response.msgIds || []),
      ...(targetGroup?.msgIds || []),
    ])
    deletedMessageIds.forEach(messageId => {
      commentsMap.value.delete(messageId)
      pinnedMessageIds.value.delete(messageId)
      selectedCardIds.value.delete(messageId)
    })
    if (deletedMessageIds.size > 0) {
      cards.value = cards.value.filter(card => !deletedMessageIds.has(card.id))
    }

    const removedGroupIds = new Set<string>([response.id, ...(response.undoGroupIds || [])])
    removedGroupIds.forEach(groupId => pinnedGroupIds.value.delete(groupId))
    groups.value = groups.value.filter(group => !removedGroupIds.has(group.id))

    if (isSpotlightOn.value) {
      const users = usersWithCards.value
      if (users.length === 0) {
        closeSpotlight()
      } else if (!users.some(u => u.byxid === spotlightFor.value?.byxid)) {
        nextSpotlight()
      }
    }
    return
  }

  if (response.undoGroupIds?.length > 0) {
    const undoIds = new Set(response.undoGroupIds)
    // The backend removes pins belonging to groups that are removed or merged.
    undoIds.forEach(groupId => pinnedGroupIds.value.delete(groupId))
    groups.value = groups.value.filter(group => !undoIds.has(group.id))
  }
  if (response.msgIds.length > 0) {
    // The server normalizes every group member to the group's category.
    // Mirror that immediately so the ungrouped and grouped views stay in sync.
    response.msgIds.forEach(messageId => {
      const card = cards.value.find(candidate => candidate.id === messageId)
      if (card) {
        card.cat = response.cat
      }
      const comments = commentsMap.value.get(messageId)
      if (comments?.length) {
        commentsMap.value.set(
          messageId,
          comments.map(comment => ({ ...comment, cat: response.cat }))
        )
      }
    })

    const index = groups.value.findIndex(group => group.id === response.id)
    if (index === -1) {
      groups.value.push(response)
    } else {
      groups.value[index] = response
    }
  }
  selectedCardIds.value.clear()
}

const onDeleteAllResponse = () => {
  window.location.reload()
}

const onCategoryChangeResponse = (response: CategoryChangeResponse) => {
  const msgId = response.id
  const newCat = response.newcat
  // Update category of message
  let index = cards.value.findIndex(x => x.id === msgId)
  if (index !== -1) {
    cards.value[index].cat = newCat
  }

  // Update category of associated comments
  const comments = commentsMap.value.get(msgId)
  if (comments && comments.length > 0) {
    const updatedComments = comments.map(c => ({
      ...c,
      cat: newCat,
    }))
    commentsMap.value.set(msgId, updatedComments)
  }
  // // Mutate in-place instead of creating a new array.
  // // Faster for large comment lists, but reactivity might not always trigger UI updates if Vue doesn’t deeply watch the comment array (depends on where it’s used in templates).
  // const comments = commentsMap.value.get(msgId)
  // if (comments) {
  //     comments.forEach(c => (c.cat = newCat))
  // }
}

const onLikeMessageResponse = (response: LikeMessageResponse) => {
  let index = cards.value.findIndex(x => x.id === response.id)
  if (index !== -1) {
    // Todo: Should whole card be updated? cards.value[index] = response. Or just the properties.
    cards.value[index].liked = response.liked
    cards.value[index].likes = response.likes
    cards.value[index].offline_likes = response.offline_likes
  }
}

const onPinResponse = (response: PinResponse) => {
  const targetSet = groups.value.some(g => g.id === response.id)
    ? pinnedGroupIds.value
    : pinnedMessageIds.value
  if (response.pin) {
    targetSet.add(response.id)
  } else {
    targetSet.delete(response.id)
  }
}

const onTimerResponse = (response: TimerResponse) => {
  // Hack: If both previous (timerExpiresInSeconds.value) and new (response.expiresInSeconds) value is the same..
  // .. the watcher downstream in CountdownTimer doesn't trigger and this causes a weird UI issue when board owner ..
  // .. again tries to start the timer with an interval duration that is exactly same as was used in the immediate previous run.
  if (timerExpiresInSeconds.value === response.expiresInSeconds) {
    // Reset to dummy value..0 is safe here.
    timerExpiresInSeconds.value = 0
    nextTick(() => {
      timerExpiresInSeconds.value = response.expiresInSeconds
    })
  } else {
    timerExpiresInSeconds.value = response.expiresInSeconds
  }
}

const onColumnsChangeResponse = (response: ColumnsChangeResponse) => {
  columns.value = response.columns.slice().sort((a, b) => a.pos - b.pos)

  // User is creating a new card or new anonymous card in a column, and that column is being disabled.
  // The message will be discarded.
  if (newCardCreationInProgress.value) {
    // Determine the category of the new card (only one is set at a time)
    const activeCategory =
      newCardCategory.value.trim() !== ''
        ? newCardCategory.value.trim()
        : newAnonymousCardCategory.value.trim() !== ''
          ? newAnonymousCardCategory.value.trim()
          : ''

    if (activeCategory !== '') {
      const columnStillExists = response.columns.some(col => col.id === activeCategory)
      // If the column the user was typing in has been disabled/removed, notify the user
      if (!columnStillExists) {
        clearNewCards() // This doesn't prevent dispatching the data to the server. That is done in onAdded().
        notifyForLostMessages({ dueToColumnChange: true })
      }
    }
  }
}

// Create a Set to track typing XIDs
const typingUsers = ref<Set<string>>(new Set())
// Track timeouts so we can reset them if the user keeps typing
const typingTimeouts = new Map<string, ReturnType<typeof setTimeout>>()

const onTypingResponse = (response: TypedResponse) => {
  if (!TYPING_ACTIVITY_ENABLED) return

  const xid = String(response.xid)

  if (!onlineUsersCardsStats.value.some(u => u.xid === xid)) return

  // Add to the active typing set
  typingUsers.value.add(xid)

  // Clear any existing timeout for this specific user
  if (typingTimeouts.has(xid)) {
    clearTimeout(typingTimeouts.get(xid)!)
  }

  // Set a timeout to remove the indicator after 2-3 seconds of inactivity
  const timeout = setTimeout(() => {
    typingUsers.value.delete(xid)
    typingTimeouts.delete(xid)
  }, TYPING_ACTIVITY_DISPLAY_TIMEOUT_MS)

  typingTimeouts.set(xid, timeout)
}

// For Edit Categories feature
const mergedCategories = ref<CategoryDefinition[]>([])
const isCategorySelectionValid = ref(true)

const hasCardsInDisabledCategories = computed(() => {
  // Collect disabled category IDs
  const disabledCatIds = mergedCategories.value.filter(cat => !cat.enabled).map(cat => cat.id)
  if (disabledCatIds.length === 0) return false

  // Check if any card belongs to any disabled category
  return cards.value.some(card => disabledCatIds.includes(card.cat))
})

const mergeCategories = () => {
  const defaultCats: CategoryDefinition[] = [...defaultCategories]

  const map = new Map<string, BoardColumn>(columns.value.map(c => [c.id, c]))

  const merged = defaultCats.map(d => {
    const override = map.get(d.id)
    return {
      id: d.id,
      color: d.color,
      colorClass: d.colorClass,
      text: override?.isDefault ? d.text : (override?.text ?? d.text), // override?.text ?? d.text,
      enabled: override !== undefined ? true : false, // override is present means, the column has been defined
      pos: override?.pos ?? defaultCats.length,
    }
  })

  merged.sort((a, b) => {
    // sort by "enabled==true" first, then by "pos"
    if (a.enabled !== b.enabled) {
      return a.enabled ? -1 : 1 // enabled=true first
    }
    return a.pos - b.pos
  })

  mergedCategories.value = merged.map((col, i) => ({
    ...col,
    pos: i + 1,
  }))
}

const handleCategoryTextUpdate = (update: { id: string; text: string }) => {
  const cat = mergedCategories.value.find(c => c.id === update.id)
  if (cat) {
    cat.text = update.text
  }
}
const handleCategoryToggle = (update: { id: string; enabled: boolean }) => {
  const cat = mergedCategories.value.find(c => c.id === update.id)
  if (cat) {
    cat.enabled = update.enabled
  }
}
const handleCategoriesReorder = (reorderedCategories: CategoryDefinition[]) => {
  mergedCategories.value = reorderedCategories
}

const handleCategorySelectionValidity = (val: boolean) => {
  isCategorySelectionValid.value = val
}

const navigateToCreate = () => {
  isBoardNotFoundDialogOpen.value = false
  router.push('/create')
}

const dispatchEvent = <T,>(eventType: string, payload: T) => {
  const event: EventRequest<T> = {
    typ: eventType,
    pyl: payload,
  }
  logMessage('Dispatching', event)
  if (socket.readyState == 1) {
    socket.send(JSON.stringify(event)) // Can throw error if socket object is "connecting". Check the docs.
  } else {
    logMessage('Socket not ready for send operation')
  }
}

const socketOnOpen = (event: Event) => {
  logMessage('[open] Connection established', event)
  isConnected.value = true
  dispatchEvent<RegisterEvent>('reg', {})
}
const socketOnClose = (event: CloseEvent) => {
  isConnected.value = false
  logMessage('Close received', event)
  if (event.code === 1008 && event.reason === 'BOARDNOTFOUND') {
    isBoardNotFoundDialogOpen.value = true
  }
}
const socketOnError = (event: Event) => {
  console.error(event)
}
const socketOnMessage = (event: MessageEvent<string>) => {
  const response = toSocketResponse(JSON.parse(event.data))
  logMessage('Response', response)

  if (response && response.typ) {
    switch (response.typ) {
      case 'reg':
        onRegisterResponse(response)
        break
      case 'joining':
        onUserJoiningResponse(response)
        break
      case 'closing':
        onUserClosingResponse(response)
        break
      case 'set':
        onSettingsResponse(response)
        break
      case 'msg':
        onSaveMessageResponse(response)
        break
      case 'del':
        onDeleteMessageResponse(response)
        break
      case 'grp':
        onGroupResponse(response)
        break
      case 'delall':
        onDeleteAllResponse()
        break
      case 'catchng':
        onCategoryChangeResponse(response)
        break
      case 'like':
        onLikeMessageResponse(response)
        break
      case 'pin':
        onPinResponse(response)
        break
      case 'timer':
        onTimerResponse(response)
        break
      case 'colreset':
        onColumnsChangeResponse(response)
        break
      case 't':
        onTypingResponse(response)
        break
    }
  }
}

const handleVisibilityChange = () => {
  // Attempt reinitializing the app (with browser reload) when websocket is closed because of inactivity
  if (document.visibilityState === 'visible' && socket.readyState !== WebSocket.OPEN) {
    window.location.reload()
  }
}

const handleConnectivity = () => {
  if (!navigator.onLine) {
    toast.error(t('dashboard.offline'), { duration: 4000 })
  }
  // if (navigator.onLine) {
  //     toast.success("You are online", { duration: 4000 })
  //     // Attempt reinitializing the app (with browser reload) when websocket is closed because of connectivity issues
  //     if (socket.readyState !== WebSocket.OPEN) {
  //         window.location.reload()
  //     }
  // }
}

onMounted(() => {
  socket = new WebSocket(
    `${env.wsProtocol}://${document.location.host}/ws/board/${board}/user/${user}/meet?nickname=${encodeURIComponent(nickname)}`
  )
  socket.onopen = socketOnOpen
  socket.onclose = socketOnClose
  socket.onerror = socketOnError
  socket.onmessage = socketOnMessage

  document.addEventListener('visibilitychange', handleVisibilityChange)
  window.addEventListener('offline', handleConnectivity)
  // window.addEventListener("online", handleConnectivity)

  if (leftSidebarContentRef.value) {
    leftSidebarObserver = new ResizeObserver(updateLeftSidebarSticky)
    leftSidebarObserver.observe(leftSidebarContentRef.value)
  }
  if (rightSidebarContentRef.value) {
    rightSidebarObserver = new ResizeObserver(updateRightSidebarSticky)
    rightSidebarObserver.observe(rightSidebarContentRef.value)
  }
  window.addEventListener('resize', updateLeftSidebarSticky)
  window.addEventListener('resize', updateRightSidebarSticky)
})

onBeforeUnmount(() => {
  // Object.values(typingTimeouts).forEach(clearTimeout)
  typingTimeouts.forEach(timeout => clearTimeout(timeout))
  typingTimeouts.clear()
})

onUnmounted(() => {
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  window.removeEventListener('offline', handleConnectivity)
  // window.removeEventListener("online", handleConnectivity)
  // if (socket && (!socket.CLOSED || !socket.CLOSING)) {
  //     socket.close(1001)
  // }
  if (
    socket &&
    (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)
  ) {
    socket.close(1000)
  }
  leftSidebarObserver?.disconnect()
  rightSidebarObserver?.disconnect()
  window.removeEventListener('resize', updateLeftSidebarSticky)
  window.removeEventListener('resize', updateRightSidebarSticky)
})
</script>

<template>
  <div class="flex h-full min-h-screen bg-gray-800 dark:bg-gray-950 text-white">
    <!-- Focus navigation panel -->
    <div
      v-if="isSpotlightOn && usersWithCards.length > 0"
      class="fixed flex items-center gap-2 top-4 left-1/2 transform -translate-x-1/2 text-white bg-black/50 border border-gray-500 px-4 py-2 rounded-lg shadow-md z-60"
    >
      <button
        class="rounded-md hover:bg-gray-200 hover:text-gray-600 cursor-pointer"
        @click="prevSpotlight"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          width="24"
          height="24"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="m15 18-6-6 6-6" />
        </svg>
      </button>
      <Avatar
        v-if="spotlightFor?.byxid !== '' && spotlightFor?.nickname !== ''"
        class="min-w-32"
        :name="spotlightFor?.nickname"
        view-type="Badge"
      />
      <div
        v-else
        class="min-w-32 inline-flex items-center justify-center overflow-hidden rounded-md px-3 py-1 bg-gray-300"
      >
        <span class="font-medium text-xs cursor-default text-gray-600 select-none">{{
          t('common.anonymous')
        }}</span>
      </div>
      <button
        class="rounded-md hover:bg-gray-200 hover:text-gray-700 mr-3 cursor-pointer"
        @click="nextSpotlight"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          width="24"
          height="24"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="m9 18 6-6-6-6" />
        </svg>
      </button>
      <button
        class="rounded-md hover:bg-gray-200 hover:text-gray-700 ml-auto cursor-pointer"
        @click="closeSpotlight"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          width="24"
          height="24"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="M18 6 6 18" />
          <path d="m6 6 12 12" />
        </svg>
      </button>
    </div>

    <!-- Dialog for Timer settings -->
    <Dialog :open="isTimerDialogOpen" class="relative z-60" @close="setIsTimerDialogOpen">
      <!-- The backdrop, rendered as a fixed sibling to the panel container -->
      <div class="fixed inset-0 bg-black/30" aria-hidden="true" />
      <div class="fixed inset-0 flex w-screen items-center justify-center p-4">
        <DialogPanel
          class="rounded-2xl bg-white dark:bg-gray-800 p-6 text-left align-middle shadow-xl"
        >
          <DialogTitle
            as="h3"
            class="text-lg font-medium leading-6 text-gray-900 dark:text-gray-200 select-none"
          >
            {{ t('dashboard.timer.title') }}
          </DialogTitle>
          <TimerPanel
            :is-countdown-in-progress="isTimerCountdownInProgress"
            @start="onTimerStart"
            @stop="onTimerStop"
          ></TimerPanel>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Dialog to share url -->
    <Dialog :open="isShareDialogOpen" class="relative z-60" @close="setIsShareDialogOpen">
      <!-- The backdrop, rendered as a fixed sibling to the panel container -->
      <div class="fixed inset-0 bg-black/30" aria-hidden="true" />
      <div class="fixed inset-0 flex w-screen items-center justify-center p-4">
        <DialogPanel
          class="max-w-sm w-full rounded-2xl bg-white dark:bg-gray-800 p-5 text-left align-middle shadow-xl"
        >
          <DialogTitle
            as="h3"
            class="text-lg font-medium leading-6 text-gray-900 dark:text-gray-200 select-none"
            >{{ t('dashboard.share.title') }}
          </DialogTitle>
          <article
            class="select-all break-all bg-slate-100 dark:bg-slate-700 dark:text-gray-100 mt-1 p-1 rounded-md text-sm"
          >
            {{ shareLink }}
          </article>
          <div class="mt-2 flex gap-2">
            <button
              type="button"
              class="flex-1 px-4 py-2 text-sm shadow-md font-medium rounded-md border bg-sky-100 hover:bg-sky-400 border-sky-300 text-sky-600 hover:text-white dark:bg-sky-800 dark:hover:bg-sky-600 dark:border-sky-700 dark:text-sky-100 hover:border-transparent select-none focus:outline-hidden focus:ring-0"
              @click="copyShareLink"
            >
              {{ t('common.copy') }}
            </button>
            <button
              type="button"
              class="flex-1 px-4 py-2 text-sm shadow-md font-medium rounded-md border bg-gray-100 hover:bg-gray-200 border-gray-300 text-gray-700 dark:bg-gray-700 dark:hover:bg-gray-600 dark:border-gray-600 dark:text-gray-200 hover:border-transparent select-none focus:outline-hidden focus:ring-0"
              @click="setIsShareDialogOpen(false)"
            >
              {{ t('common.close') }}
            </button>
          </div>
          <!-- QR Code -->
          <div class="flex flex-col items-center mt-2">
            <img
              :src="qrCodeDataUri"
              :alt="t('dashboard.share.qrAltText')"
              class="bg-white rounded-lg shadow-sm size-40 select-none"
            />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400 text-center select-none">
              {{ t('dashboard.share.qrHelp') }}
            </p>
          </div>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Dialog for Language selection -->
    <Dialog :open="isLanguageDialogOpen" class="relative z-60" @close="setIsLanguageDialogOpen">
      <!-- The backdrop, rendered as a fixed sibling to the panel container -->
      <div class="fixed inset-0 bg-black/30" aria-hidden="true" />
      <div class="fixed inset-0 flex w-screen items-center justify-center p-4">
        <DialogPanel
          class="max-w-sm rounded-2xl bg-white dark:bg-gray-800 p-6 text-left align-middle shadow-xl"
        >
          <div class="flex flex-wrap gap-2">
            <button
              v-for="lang in languageOptions"
              :key="lang.code"
              class="px-3 py-1.5 text-sm rounded-lg border transition-colors"
              :class="[
                locale === lang.code
                  ? 'bg-blue-100 border-blue-200 text-blue-800 dark:bg-blue-900/30 dark:border-blue-800 dark:text-blue-200'
                  : 'bg-gray-100 border-gray-200 text-gray-700 hover:bg-gray-200 dark:bg-slate-700 dark:border-slate-600 dark:text-slate-200 dark:hover:bg-slate-600',
              ]"
              @click="onLanguageSelect(lang.code)"
            >
              {{ lang.name }}
            </button>
          </div>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Dialog for DeleteAll Confirmation -->
    <Dialog :open="isDeleteAllDialogOpen" class="relative z-60" @close="setIsDeleteAllDialogOpen">
      <!-- The backdrop, rendered as a fixed sibling to the panel container -->
      <div class="fixed inset-0 bg-black/30" aria-hidden="true" />
      <div class="fixed inset-0 flex w-screen items-center justify-center p-4">
        <DialogPanel
          class="max-w-sm rounded-2xl bg-white dark:bg-gray-800 p-6 text-left align-middle shadow-xl"
        >
          <DialogTitle
            as="h3"
            class="text-lg font-medium leading-6 text-gray-900 dark:text-gray-200 select-none"
            >{{ t('dashboard.delete.title') }}
          </DialogTitle>
          <p class="text-gray-900 dark:text-gray-200 select-none">
            {{ t('dashboard.delete.text') }}
          </p>
          <div class="flex justify-center mt-4 space-x-2">
            <button
              type="button"
              class="px-4 py-2 text-sm w-full shadow-md font-medium rounded-md border bg-sky-100 hover:bg-sky-400 border-sky-300 text-sky-600 hover:text-white dark:bg-sky-800 dark:hover:bg-sky-600 dark:border-sky-700 dark:text-sky-100 hover:border-transparent select-none focus:outline-hidden focus:ring-0"
              @click="setIsDeleteAllDialogOpen(false)"
            >
              {{ t('dashboard.delete.cancelDelete') }}
            </button>
            <button
              type="button"
              class="px-4 py-2 text-sm w-full shadow-md font-medium rounded-md border bg-red-100 hover:bg-red-400 border-red-300 text-red-600 hover:text-white hover:border-transparent dark:bg-red-800 dark:hover:bg-red-600 dark:border-red-700 dark:text-red-100 select-none focus:outline-hidden focus:ring-0"
              @click="deleteAll()"
            >
              {{ t('dashboard.delete.continueDelete') }}
            </button>
          </div>
          <p
            v-if="boardExpiryLocalTime !== ''"
            class="flex justify-items-normal mt-4 text-xs text-slate-400 select-none max-w-xs"
          >
            {{ t('dashboard.autoDeleteSchedule', { date: boardExpiryLocalTime }) }}
          </p>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Dialog for Delete Card Confirmation -->
    <Dialog :open="isDeleteCardDialogOpen" class="relative z-60" @close="setIsDeleteCardDialogOpen">
      <!-- The backdrop, rendered as a fixed sibling to the panel container -->
      <div class="fixed inset-0 bg-black/30" aria-hidden="true" />
      <div class="fixed inset-0 flex w-screen items-center justify-center p-4">
        <DialogPanel
          class="max-w-sm rounded-2xl bg-white dark:bg-gray-800 p-6 text-left align-middle shadow-xl"
        >
          <DialogTitle
            as="h3"
            class="text-lg font-medium leading-6 text-gray-900 dark:text-gray-200 select-none"
            >{{ t('dashboard.delete.title') }}
          </DialogTitle>
          <p class="text-gray-900 dark:text-gray-200 select-none mt-1">
            {{ t('dashboard.delete.text') }}
          </p>
          <div class="flex justify-center mt-4 space-x-2">
            <button
              type="button"
              class="px-4 py-2 text-sm w-full shadow-md font-medium rounded-md border bg-sky-100 hover:bg-sky-400 border-sky-300 text-sky-600 hover:text-white dark:bg-sky-800 dark:hover:bg-sky-600 dark:border-sky-700 dark:text-sky-100 hover:border-transparent select-none focus:outline-hidden focus:ring-0"
              @click="setIsDeleteCardDialogOpen(false)"
            >
              {{ t('dashboard.delete.cancelDelete') }}
            </button>
            <button
              type="button"
              class="px-4 py-2 text-sm w-full shadow-md font-medium rounded-md border bg-red-100 hover:bg-red-400 border-red-300 text-red-600 hover:text-white hover:border-transparent dark:bg-red-800 dark:hover:bg-red-600 dark:border-red-700 dark:text-red-100 select-none focus:outline-hidden focus:ring-0"
              @click="confirmDeleteCard()"
            >
              {{ t('dashboard.delete.continueDelete') }}
            </button>
          </div>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Dialog for Delete Group Confirmation -->
    <Dialog
      :open="isDeleteGroupDialogOpen"
      class="relative z-60"
      @close="setIsDeleteGroupDialogOpen"
    >
      <!-- The backdrop, rendered as a fixed sibling to the panel container -->
      <div class="fixed inset-0 bg-black/30" aria-hidden="true" />
      <div class="fixed inset-0 flex w-screen items-center justify-center p-4">
        <DialogPanel
          class="max-w-sm rounded-2xl bg-white dark:bg-gray-800 p-6 text-left align-middle shadow-xl"
        >
          <DialogTitle
            as="h3"
            class="text-lg font-medium leading-6 text-gray-900 dark:text-gray-200 select-none"
            >{{ t('dashboard.group.deleteTitle') }}
          </DialogTitle>
          <p class="text-gray-900 dark:text-gray-200 select-none mt-1">
            {{ t('dashboard.group.deleteText') }}
          </p>
          <div class="flex justify-center mt-4 space-x-2">
            <button
              type="button"
              class="px-4 py-2 text-sm w-full shadow-md font-medium rounded-md border bg-sky-100 hover:bg-sky-400 border-sky-300 text-sky-600 hover:text-white dark:bg-sky-800 dark:hover:bg-sky-600 dark:border-sky-700 dark:text-sky-100 hover:border-transparent select-none focus:outline-hidden focus:ring-0"
              @click="setIsDeleteGroupDialogOpen(false)"
            >
              {{ t('dashboard.delete.cancelDelete') }}
            </button>
            <button
              type="button"
              class="px-4 py-2 text-sm w-full shadow-md font-medium rounded-md border bg-red-100 hover:bg-red-400 border-red-300 text-red-600 hover:text-white hover:border-transparent dark:bg-red-800 dark:hover:bg-red-600 dark:border-red-700 dark:text-red-100 select-none focus:outline-hidden focus:ring-0"
              @click="confirmDeleteGroup()"
            >
              {{ t('dashboard.delete.continueDelete') }}
            </button>
          </div>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Dialog for Column editing -->
    <Dialog :open="isColumnEditDialogOpen" class="relative z-60" @close="setIsColumnEditDialogOpen">
      <!-- The backdrop, rendered as a fixed sibling to the panel container -->
      <div class="fixed inset-0 bg-black/30" aria-hidden="true" />
      <div class="fixed inset-0 flex w-screen items-center justify-center p-4">
        <DialogPanel
          class="w-full max-w-89 min-w-60 rounded-2xl bg-white dark:bg-gray-800 p-6 text-left align-middle shadow-xl"
        >
          <CategoryEditor
            :categories="mergedCategories"
            @category-text-update="handleCategoryTextUpdate"
            @category-toggle="handleCategoryToggle"
            @categories-reorder="handleCategoriesReorder"
            @valid="handleCategorySelectionValidity"
          >
          </CategoryEditor>
          <p
            v-show="hasCardsInDisabledCategories"
            class="text-sm text-red-600 dark:text-red-300 mt-2 select-none"
          >
            {{ t('dashboard.columns.cannotDisable') }}
          </p>
          <button
            type="button"
            class="px-4 py-2 mt-2 text-sm w-full shadow-md font-medium rounded-md border bg-sky-100 hover:bg-sky-400 border-sky-300 text-sky-600 hover:text-white hover:border-transparent disabled:bg-gray-300 disabled:text-gray-500 disabled:border-gray-400 disabled:cursor-not-allowed dark:disabled:bg-gray-300 dark:disabled:text-gray-500 dark:disabled:border-gray-400 dark:bg-sky-800 dark:hover:bg-sky-600 dark:border-sky-700 dark:text-sky-100 select-none focus:outline-hidden focus:ring-0"
            :disabled="hasCardsInDisabledCategories || !isCategorySelectionValid"
            @click="saveCategoryChanges"
          >
            {{ t('dashboard.columns.update') }}
          </button>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Dialog for Ownership Transfer -->
    <TransferOwnershipModal
      :is-open="isTransferOwnershipModalOpen"
      :preselected-xid="transferOwnershipSelectedXid"
      :users="allOtherUsers"
      @close="isTransferOwnershipModalOpen = false"
      @transfer="onTransferOwnership"
    />

    <!-- Dialog for Reclaiming Ownership -->
    <Dialog :open="isReclaimDialogOpen" class="relative z-60" @close="setIsReclaimDialogOpen">
      <div class="fixed inset-0 bg-black/30 dark:bg-black/60" aria-hidden="true" />
      <div class="fixed inset-0 flex items-center justify-center p-4">
        <DialogPanel
          class="w-full max-w-sm rounded-xl bg-white dark:bg-slate-800 p-6 shadow-xl space-y-6"
        >
          <DialogTitle class="text-xl font-medium text-slate-800 dark:text-slate-100">
            {{ t('transferOwnership.reclaim.title') }}
          </DialogTitle>

          <div class="space-y-4">
            <label class="block text-sm font-medium text-slate-700 dark:text-slate-300">
              {{ t('transferOwnership.reclaim.text') }}
            </label>
          </div>

          <div class="flex justify-end gap-3 mt-6">
            <button
              type="button"
              class="rounded-md border border-slate-300 dark:border-slate-600 px-4 py-2 text-sm font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-700"
              @click="setIsReclaimDialogOpen(false)"
            >
              {{ t('transferOwnership.cancel') }}
            </button>
            <button
              class="inline-flex justify-center rounded-md border border-transparent bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-700 disabled:opacity-50"
              @click="reclaimBoard"
            >
              {{ t('transferOwnership.reclaim.confirm') }}
            </button>
          </div>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Welcome Dialog for new board owner -->
    <Dialog :open="isWelcomeDialogOpen" class="relative z-60" @close="closeWelcomeDialog">
      <div class="fixed inset-0 bg-black/30 dark:bg-black/60" aria-hidden="true" />
      <div class="fixed inset-0 flex items-center justify-center p-4">
        <DialogPanel
          class="w-full max-w-sm rounded-xl bg-white dark:bg-slate-800 p-6 shadow-xl space-y-5"
        >
          <DialogTitle class="text-xl font-medium text-slate-800 dark:text-slate-100">
            {{ t('dashboard.welcome.title') }}
          </DialogTitle>

          <p v-if="boardExpiryLocalTime !== ''" class="text-sm text-slate-600 dark:text-slate-300">
            {{ t('dashboard.autoDeleteSchedule', { date: boardExpiryLocalTime }) }}
          </p>

          <div class="space-y-2">
            <p class="text-sm text-slate-600 dark:text-slate-300">
              {{ t('dashboard.welcome.maskInfo') }}
            </p>
            <div class="flex items-center justify-between">
              <span class="text-sm font-medium text-slate-700 dark:text-slate-200">{{
                isMasked ? t('dashboard.welcome.maskOnLabel') : t('dashboard.welcome.maskOffLabel')
              }}</span>
              <Switch
                :model-value="isMasked"
                :class="isMasked ? 'bg-sky-600' : 'bg-gray-300 dark:bg-gray-600'"
                class="relative inline-flex h-6 w-11 items-center rounded-full transition-colors focus:outline-none focus:ring-2 focus:ring-sky-500 focus:ring-offset-2 dark:focus:ring-offset-slate-800"
                @update:model-value="toggleMaskFromWelcome"
              >
                <span
                  :class="isMasked ? 'translate-x-6' : 'translate-x-1'"
                  class="inline-block h-4 w-4 transform rounded-full bg-white transition-transform"
                />
              </Switch>
            </div>
          </div>

          <div class="flex justify-end">
            <button
              type="button"
              class="inline-flex justify-center rounded-md border border-transparent bg-sky-600 px-5 py-2 text-sm font-medium text-white hover:bg-sky-700 focus:outline-none focus:ring-2 focus:ring-sky-500 focus:ring-offset-2 dark:focus:ring-offset-slate-800"
              @click="closeWelcomeDialog"
            >
              {{ t('dashboard.welcome.ok') }}
            </button>
          </div>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Board not found dialog -->
    <Dialog :open="isBoardNotFoundDialogOpen" class="relative z-60" @close="() => {}">
      <div class="fixed inset-0 bg-black/30 dark:bg-black/60" aria-hidden="true" />

      <div class="fixed inset-0 flex items-center justify-center p-4">
        <DialogPanel
          class="w-full max-w-sm rounded-xl bg-white dark:bg-slate-800 p-6 shadow-xl space-y-6 text-center"
        >
          <div class="space-y-2">
            <DialogTitle class="text-xl font-bold text-slate-800 dark:text-slate-100">
              {{ t('dashboard.notFound.title') }}
            </DialogTitle>
            <p class="text-sm text-slate-500 dark:text-slate-400">
              {{ t('dashboard.notFound.text') }}
            </p>
          </div>

          <div class="flex flex-col space-y-3">
            <button
              type="button"
              class="w-full inline-flex justify-center rounded-md border border-transparent bg-sky-600 px-5 py-2.5 text-sm font-semibold text-white hover:bg-sky-700 focus:outline-none focus:ring-2 focus:ring-sky-500 focus:ring-offset-2 dark:focus:ring-offset-slate-800 transition-colors"
              @click="navigateToCreate"
            >
              {{ t('dashboard.notFound.createNewBoard') }}
            </button>
          </div>

          <hr class="border-slate-200 dark:border-slate-700" />

          <div class="text-xs text-slate-500 dark:text-slate-400">
            <p>
              ❤️ QuickRetro?
              <a
                href="https://github.com/vijeeshr/quickretro"
                target="_blank"
                rel="noopener noreferrer"
                class="text-sky-600 dark:text-sky-400 hover:underline font-medium"
              >
                {{ t('dashboard.notFound.supportText') }}
              </a>
            </p>
          </div>
        </DialogPanel>
      </div>
    </Dialog>

    <!-- Left Sidebar -->
    <div class="w-16 p-3" :class="{ 'sticky top-0 self-start': isLeftSidebarSticky }">
      <div ref="leftSidebarContentRef">
        <!-- Timer -->
        <Popover v-if="isOwner" class="relative flex flex-col items-center mx-auto mb-2">
          <PopoverButton
            as="div"
            class="flex flex-col items-center focus:outline-none group cursor-pointer"
          >
            <CountdownTimer
              :time-left-in-seconds="timerExpiresInSeconds"
              :title="t('dashboard.timer.tooltip')"
              class="inline-flex items-center justify-center overflow-hidden rounded-full w-10 h-10 text-[0.825rem] leading-4 font-bold text-white cursor-pointer group-hover:scale-110 transition-transform"
              @countdown-progress-update="onCountdownProgressUpdate"
              @one-minute-left-warning="onOneMinuteLeftWarning"
              @countdown-completed="onCountdownCompleted"
            />
            <span
              class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.75 select-none text-center"
              >{{ t('dashboard.timer.shortText') }}</span
            >
          </PopoverButton>
          <teleport to="body">
            <PopoverPanel
              v-slot="{ close }"
              :class="{ fixed: isLeftSidebarSticky, absolute: !isLeftSidebarSticky }"
              class="left-15 top-8 -translate-y-1/2 ml-2 z-61"
            >
              <div
                class="flex items-center gap-1 bg-gray-900/95 backdrop-blur-sm border border-gray-700 dark:border-gray-500 rounded-lg p-1.5 shadow-xl whitespace-nowrap"
              >
                <!-- Preset buttons when timer is NOT running -->
                <template v-if="!isTimerCountdownInProgress">
                  <button
                    v-for="preset in [1, 5, 10, 15]"
                    :key="preset"
                    type="button"
                    class="px-2 py-1 text-xs font-semibold rounded-md bg-sky-600/20 text-sky-300 hover:bg-sky-500 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                    @click="onTimerPresetStart(preset, close)"
                  >
                    {{ preset }}m
                  </button>
                </template>
                <!-- Stop button when timer IS running -->
                <template v-else>
                  <button
                    type="button"
                    class="p-1.5 rounded-md bg-red-600/20 text-red-400 hover:bg-red-500 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                    :title="t('common.stop')"
                    @click="onTimerStopFromPopover(close)"
                  >
                    <svg
                      xmlns="http://www.w3.org/2000/svg"
                      viewBox="0 0 20 20"
                      fill="currentColor"
                      class="w-4 h-4"
                    >
                      <path
                        d="M5.25 3A2.25 2.25 0 0 0 3 5.25v9.5A2.25 2.25 0 0 0 5.25 17h9.5A2.25 2.25 0 0 0 17 14.75v-9.5A2.25 2.25 0 0 0 14.75 3h-9.5Z"
                      />
                    </svg>
                  </button>
                </template>
                <!-- Divider -->
                <div class="w-px h-5 bg-gray-600 mx-0.5"></div>
                <!-- Clock icon to open full timer dialog -->
                <button
                  type="button"
                  class="p-1.5 rounded-md text-gray-400 hover:bg-gray-700 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                  :title="t('dashboard.timer.title')"
                  @click="openTimerDialogFromPopover(close)"
                >
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 20 20"
                    fill="currentColor"
                    class="w-4 h-4"
                  >
                    <path
                      fill-rule="evenodd"
                      d="M10 18a8 8 0 1 0 0-16 8 8 0 0 0 0 16Zm.75-13a.75.75 0 0 0-1.5 0v5c0 .414.336.75.75.75h4a.75.75 0 0 0 0-1.5h-3.25V5Z"
                      clip-rule="evenodd"
                    />
                  </svg>
                </button>
                <!-- Close button -->
                <button
                  type="button"
                  class="absolute -top-2 -right-2 w-4 h-4 flex items-center justify-center rounded-full bg-gray-800 border border-gray-600 text-gray-400 hover:bg-gray-700 hover:text-white transition-colors focus:outline-none cursor-pointer shadow-md"
                  @click="close"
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
                    <path d="M18 6 6 18" />
                    <path d="m6 6 12 12" />
                  </svg>
                </button>
              </div>
            </PopoverPanel>
          </teleport>
        </Popover>
        <CountdownTimer
          v-else
          :time-left-in-seconds="timerExpiresInSeconds"
          :title="t('dashboard.timer.tooltip')"
          class="inline-flex items-center justify-center overflow-hidden rounded-full w-10 h-10 text-[0.825rem] leading-4 font-bold text-white ml-auto mx-auto mb-2 cursor-default"
          @countdown-progress-update="onCountdownProgressUpdate"
          @one-minute-left-warning="onOneMinuteLeftWarning"
          @countdown-completed="onCountdownCompleted"
        />

        <!-- Share -->
        <div
          :title="t('dashboard.share.toolTip')"
          class="flex flex-col items-center mb-2 group cursor-pointer"
          @click="share"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            fill="none"
            viewBox="0 0 24 24"
            stroke-width="1.5"
            stroke="currentColor"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M7.217 10.907a2.25 2.25 0 1 0 0 2.186m0-2.186c.18.324.283.696.283 1.093s-.103.77-.283 1.093m0-2.186 9.566-5.314m-9.566 7.5 9.566 5.314m0 0a2.25 2.25 0 1 0 3.935 2.186 2.25 2.25 0 0 0-3.935-2.186Zm0-12.814a2.25 2.25 0 1 0 3.933-2.185 2.25 2.25 0 0 0-3.933 2.185Z"
            />
          </svg>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('dashboard.share.shortText') }}</span
          >
        </div>

        <!-- Mask controls -->
        <div
          v-if="isOwner"
          :title="!isMasked ? t('dashboard.mask.maskTooltip') : t('dashboard.mask.unmaskTooltip')"
          class="flex flex-col items-center mb-2 group cursor-pointer"
          @click="mask"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
            :class="{ hidden: isMasked }"
          >
            <path d="m15 18-.722-3.25" />
            <path d="M2 8a10.645 10.645 0 0 0 20 0" />
            <path d="m20 15-1.726-2.05" />
            <path d="m4 15 1.726-2.05" />
            <path d="m9 18 .722-3.25" />
          </svg>
          <svg
            xmlns="http://www.w3.org/2000/svg"
            fill="none"
            viewBox="0 0 24 24"
            stroke-width="1.5"
            stroke="currentColor"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
            :class="{ hidden: !isMasked }"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M2.036 12.322a1.012 1.012 0 0 1 0-.639C3.423 7.51 7.36 4.5 12 4.5c4.638 0 8.573 3.007 9.963 7.178.07.207.07.431 0 .639C20.577 16.49 16.64 19.5 12 19.5c-4.638 0-8.573-3.007-9.963-7.178Z"
            />
            <circle cx="12" cy="12" r="3" />
          </svg>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{
              isMasked ? t('dashboard.mask.unmaskShortText') : t('dashboard.mask.maskShortText')
            }}</span
          >
        </div>

        <!-- Lock controls -->
        <div
          v-if="isOwner"
          :title="!isLocked ? t('dashboard.lock.lockTooltip') : t('dashboard.lock.unlockTooltip')"
          class="flex flex-col items-center mb-2 group cursor-pointer"
          @click="lock"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            fill="none"
            viewBox="0 0 24 24"
            stroke-width="1.5"
            stroke="currentColor"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
            :class="{ hidden: isLocked }"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M16.5 10.5V6.75a4.5 4.5 0 1 0-9 0v3.75m-.75 11.25h10.5a2.25 2.25 0 0 0 2.25-2.25v-6.75a2.25 2.25 0 0 0-2.25-2.25H6.75a2.25 2.25 0 0 0-2.25 2.25v6.75a2.25 2.25 0 0 0 2.25 2.25Z"
            />
          </svg>
          <svg
            xmlns="http://www.w3.org/2000/svg"
            fill="none"
            viewBox="0 0 24 24"
            stroke-width="1.5"
            stroke="currentColor"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
            :class="{ hidden: !isLocked }"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M13.5 10.5V6.75a4.5 4.5 0 1 1 9 0v3.75M3.75 21.75h10.5a2.25 2.25 0 0 0 2.25-2.25v-6.75a2.25 2.25 0 0 0-2.25-2.25H3.75a2.25 2.25 0 0 0-2.25 2.25v6.75a2.25 2.25 0 0 0 2.25 2.25Z"
            />
          </svg>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{
              isLocked ? t('dashboard.lock.unlockShortText') : t('dashboard.lock.lockShortText')
            }}</span
          >
        </div>

        <!-- Print (horizontal mini-popover menu) -->
        <div v-if="isOwner" class="relative flex flex-col items-center mb-2 group">
          <button
            type="button"
            class="transition-all select-none focus:outline-none cursor-pointer group-hover:scale-110"
            :title="t('dashboard.print.tooltip')"
            @click="generateDocument(false, false)"
          >
            <svg
              xmlns="http://www.w3.org/2000/svg"
              fill="none"
              viewBox="0 0 24 24"
              stroke-width="1.5"
              stroke="currentColor"
              class="w-8 h-8"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M19.5 14.25v-2.625a3.375 3.375 0 0 0-3.375-3.375h-1.5A1.125 1.125 0 0 1 13.5 7.125v-1.5a3.375 3.375 0 0 0-3.375-3.375H8.25m.75 12 3 3m0 0 3-3m-3 3v-6m-1.5-9H5.625c-.621 0-1.125.504-1.125 1.125v17.25c0 .621.504 1.125 1.125 1.125h12.75c.621 0 1.125-.504 1.125-1.125V11.25a9 9 0 0 0-9-9Z"
              />
            </svg>
          </button>

          <Popover v-if="isOwner">
            <div ref="filterButtonRef" class="relative w-8">
              <PopoverButton
                v-slot="{ open }"
                as="div"
                class="flex flex-col items-center focus:outline-none group cursor-pointer w-8 h-4 rounded-b text-gray-400 hover:text-white hover:bg-gray-700"
                @click="calcFilterPopoverPosition"
              >
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  viewBox="0 0 16 16"
                  fill="currentColor"
                  class="w-4 h-4 transform transition-transform duration-200"
                  :class="{ 'rotate-180': open }"
                >
                  <path
                    fill-rule="evenodd"
                    d="M12.78 7.595a.75.75 0 0 1 0 1.06l-3.25 3.25a.75.75 0 0 1-1.06-1.06l2.72-2.72-2.72-2.72a.75.75 0 0 1 1.06-1.06l3.25 3.25Zm-8.25-3.25 3.25 3.25a.75.75 0 0 1 0 1.06l-3.25 3.25a.75.75 0 0 1-1.06-1.06l2.72-2.72-2.72-2.72a.75.75 0 0 1 1.06-1.06Z"
                    clip-rule="evenodd"
                  />
                </svg>
              </PopoverButton>
            </div>
            <teleport to="body">
              <PopoverPanel
                v-slot="{ close }"
                :class="{ fixed: isLeftSidebarSticky, absolute: !isLeftSidebarSticky }"
                class="left-15 top-8 -translate-y-1/2 ml-2 z-61"
                :style="filterPopoverPanelStyle"
              >
                <div
                  class="flex items-center gap-1 bg-gray-900/95 backdrop-blur-sm border border-gray-700 dark:border-gray-500 rounded-lg p-1.5 shadow-xl whitespace-nowrap"
                >
                  <button
                    type="button"
                    class="p-1.5 rounded-md text-gray-400 hover:bg-gray-700 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                    :title="t('dashboard.print.withNamesTooltip')"
                    @click="(generateDocument(false, true), close())"
                  >
                    <svg
                      xmlns="http://www.w3.org/2000/svg"
                      viewBox="0 0 16 16"
                      fill="currentColor"
                      class="w-4 h-4"
                    >
                      <path
                        d="M8.5 4.5a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0ZM10.9 12.006c.11.542-.348.994-.9.994H2c-.553 0-1.01-.452-.902-.994a5.002 5.002 0 0 1 9.803 0ZM14.002 12h-1.59a2.556 2.556 0 0 0-.04-.29 6.476 6.476 0 0 0-1.167-2.603 3.002 3.002 0 0 1 3.633 1.911c.18.522-.283.982-.836.982ZM12 8a2 2 0 1 0 0-4 2 2 0 0 0 0 4Z"
                      />
                    </svg>
                  </button>

                  <button
                    type="button"
                    class="p-1.5 rounded-md text-gray-400 hover:bg-gray-700 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                    :title="t('dashboard.print.withCommentsTooltip')"
                    @click="(generateDocument(true, false), close())"
                  >
                    <svg
                      xmlns="http://www.w3.org/2000/svg"
                      viewBox="0 0 16 16"
                      fill="currentColor"
                      class="w-4 h-4"
                    >
                      <path
                        fill-rule="evenodd"
                        d="M1 8c0-3.43 3.262-6 7-6s7 2.57 7 6-3.262 6-7 6c-.423 0-.838-.032-1.241-.094-.9.574-1.941.948-3.06 1.06a.75.75 0 0 1-.713-1.14c.232-.378.395-.804.469-1.26C1.979 11.486 1 9.86 1 8Z"
                        clip-rule="evenodd"
                      />
                    </svg>
                  </button>

                  <button
                    type="button"
                    class="p-1.5 rounded-md text-gray-400 hover:bg-gray-700 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                    :title="t('dashboard.print.withAllTooltip')"
                    @click="(generateDocument(true, true), close())"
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
                      <path
                        d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"
                      />
                      <path d="M14 2v5a1 1 0 0 0 1 1h5" />
                      <path d="M10 9H8" />
                      <path d="M16 13H8" />
                      <path d="M16 17H8" />
                    </svg>
                  </button>
                  <!-- Close button -->
                  <button
                    type="button"
                    class="absolute -top-2 -right-2 w-4 h-4 flex items-center justify-center rounded-full bg-gray-800 border border-gray-600 text-gray-400 hover:bg-gray-700 hover:text-white transition-colors focus:outline-none cursor-pointer shadow-md"
                    @click="close"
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
                      <path d="M18 6 6 18" />
                      <path d="m6 6 12 12" />
                    </svg>
                  </button>
                </div>
              </PopoverPanel>
            </teleport>
          </Popover>

          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.75 select-none text-center"
            >{{ t('dashboard.print.shortText') }}</span
          >
        </div>

        <!-- Print (vertical mini-popover menu) -->
        <!-- <div v-if="isOwner" class="relative flex flex-col items-center mb-2 group">
          <button
            type="button"
            class="transition-all select-none focus:outline-none cursor-pointer group-hover:scale-110"
            :title="t('dashboard.print.tooltip')"
            @click="generateDocument(false, false)"
          >
            <svg
              xmlns="http://www.w3.org/2000/svg"
              fill="none"
              viewBox="0 0 24 24"
              stroke-width="1.5"
              stroke="currentColor"
              class="w-8 h-8"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M19.5 14.25v-2.625a3.375 3.375 0 0 0-3.375-3.375h-1.5A1.125 1.125 0 0 1 13.5 7.125v-1.5a3.375 3.375 0 0 0-3.375-3.375H8.25m.75 12 3 3m0 0 3-3m-3 3v-6m-1.5-9H5.625c-.621 0-1.125.504-1.125 1.125v17.25c0 .621.504 1.125 1.125 1.125h12.75c.621 0 1.125-.504 1.125-1.125V11.25a9 9 0 0 0-9-9Z"
              />
            </svg>
          </button>

          <Popover v-slot="{ open }" class="relative w-8">
            <PopoverButton
              class="flex items-center justify-center w-8 h-4 rounded-b text-gray-400 hover:text-white hover:bg-gray-700 transition cursor-pointer focus:outline-none"
            >
              <svg
                xmlns="http://www.w3.org/2000/svg"
                viewBox="0 0 20 20"
                fill="currentColor"
                class="w-4 h-4 transform transition-transform duration-200"
                :class="{ 'rotate-180': open }"
              >
                <path
                  fill-rule="evenodd"
                  d="M5.22 8.22a.75.75 0 0 1 1.06 0L10 11.94l3.72-3.72a.75.75 0 1 1 1.06 1.06l-4.25 4.25a.75.75 0 0 1-1.06 0L5.22 9.28a.75.75 0 0 1 0-1.06Z"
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
                class="absolute left-0 mt-1 w-8 bg-gray-900 border border-gray-700 rounded shadow-xl flex flex-col items-center gap-1 p-1 z-50"
              >
                <button
                  type="button"
                  class="flex items-center justify-center w-6 h-6 rounded transition cursor-pointer hover:scale-110 text-gray-400 hover:text-white"
                  :title="t('dashboard.print.withNamesTooltip')"
                  @click="(generateDocument(false, true), close())"
                >
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 16 16"
                    fill="currentColor"
                    class="w-4 h-4"
                  >
                    <path
                      d="M8.5 4.5a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0ZM10.9 12.006c.11.542-.348.994-.9.994H2c-.553 0-1.01-.452-.902-.994a5.002 5.002 0 0 1 9.803 0ZM14.002 12h-1.59a2.556 2.556 0 0 0-.04-.29 6.476 6.476 0 0 0-1.167-2.603 3.002 3.002 0 0 1 3.633 1.911c.18.522-.283.982-.836.982ZM12 8a2 2 0 1 0 0-4 2 2 0 0 0 0 4Z"
                    />
                  </svg>
                </button>

                <button
                  type="button"
                  class="flex items-center justify-center w-6 h-6 rounded transition cursor-pointer hover:scale-110 text-gray-400 hover:text-white"
                  :title="t('dashboard.print.withCommentsTooltip')"
                  @click="(generateDocument(true, false), close())"
                >
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 16 16"
                    fill="currentColor"
                    class="w-4 h-4"
                  >
                    <path
                      fill-rule="evenodd"
                      d="M1 8c0-3.43 3.262-6 7-6s7 2.57 7 6-3.262 6-7 6c-.423 0-.838-.032-1.241-.094-.9.574-1.941.948-3.06 1.06a.75.75 0 0 1-.713-1.14c.232-.378.395-.804.469-1.26C1.979 11.486 1 9.86 1 8Z"
                      clip-rule="evenodd"
                    />
                  </svg>
                </button>

                <button
                  type="button"
                  class="flex items-center justify-center w-6 h-6 rounded transition cursor-pointer hover:scale-110 text-gray-400 hover:text-white"
                  :title="t('dashboard.print.withAllTooltip')"
                  @click="(generateDocument(true, true), close())"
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
                    <path
                      d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"
                    />
                    <path d="M14 2v5a1 1 0 0 0 1 1h5" />
                    <path d="M10 9H8" />
                    <path d="M16 13H8" />
                    <path d="M16 17H8" />
                  </svg>
                </button>
              </PopoverPanel>
            </transition>
          </Popover>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('dashboard.print.shortText') }}</span
          >
        </div> -->

        <!-- Theme -->
        <div class="flex flex-col items-center mb-2 group cursor-pointer">
          <DarkModeToggle class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform" />
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('dashboard.theme.shortText') }}</span
          >
        </div>

        <!-- Focus -->
        <div
          :title="t('dashboard.spotlight.tooltip')"
          class="flex flex-col items-center mb-2 group cursor-pointer"
          @click="openSpotlight"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
          >
            <circle cx="12" cy="12" r="3" />
            <path d="M3 7V5a2 2 0 0 1 2-2h2" />
            <path d="M17 3h2a2 2 0 0 1 2 2v2" />
            <path d="M21 17v2a2 2 0 0 1-2 2h-2" />
            <path d="M7 21H5a2 2 0 0 1-2-2v-2" />
          </svg>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('dashboard.spotlight.shortText') }}</span
          >
        </div>

        <!-- Sort -->
        <div
          v-if="hasLikedCards || hasCommentedCards"
          class="flex flex-col items-center mb-2 group"
        >
          <button
            type="button"
            class="transition-all select-none focus:outline-none cursor-pointer group-hover:scale-110"
            :title="t('dashboard.filter.tooltip')"
            @click="cycleSortOrder"
          >
            <svg
              xmlns="http://www.w3.org/2000/svg"
              fill="none"
              viewBox="0 0 24 24"
              stroke-width="1.5"
              stroke="currentColor"
              class="w-8 h-8 mx-auto transition-transform duration-200"
              :class="{
                'text-red-400': activeSort === 'likes',
                'text-sky-500': activeSort === 'comments',
              }"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M3 4.5h14.25M3 9h9.75M3 13.5h5.25m5.25-.75L17.25 9m0 0L21 12.75M17.25 9v12"
              />
            </svg>
          </button>
          <div class="grid grid-cols-2">
            <!-- Sort by Likes Button -->
            <button
              type="button"
              class="transition-colors select-none focus:outline-none cursor-pointer"
              :title="t('dashboard.filter.likesMiniTooltip')"
              @click="toggleSortByLikes"
            >
              <svg
                xmlns="http://www.w3.org/2000/svg"
                viewBox="0 0 16 16"
                fill="currentColor"
                class="w-4 h-4 transition-colors duration-200"
                :class="{
                  'text-red-400': activeSort === 'likes',
                  'text-gray-400 hover:text-white': activeSort !== 'likes',
                }"
              >
                <path
                  d="M2.09 15a1 1 0 0 0 1-1V8a1 1 0 1 0-2 0v6a1 1 0 0 0 1 1ZM5.765 13H4.09V8c.663 0 1.218-.466 1.556-1.037a4.02 4.02 0 0 1 1.358-1.377c.478-.292.907-.706.989-1.26V4.32a9.03 9.03 0 0 0 0-2.642c-.028-.194.048-.394.224-.479A2 2 0 0 1 11.09 3c0 .812-.08 1.605-.235 2.371a.521.521 0 0 0 .502.629h1.733c1.104 0 2.01.898 1.901 1.997a19.831 19.831 0 0 1-1.081 4.788c-.27.747-.998 1.215-1.793 1.215H9.414c-.215 0-.428-.035-.632-.103l-2.384-.794A2.002 2.002 0 0 0 5.765 13Z"
                />
              </svg>
            </button>
            <!-- Sort by Comments Button -->
            <button
              type="button"
              class="transition-colors select-none focus:outline-none cursor-pointer"
              :title="t('dashboard.filter.commentsMiniTooltip')"
              @click="toggleSortByComments"
            >
              <svg
                xmlns="http://www.w3.org/2000/svg"
                viewBox="0 0 16 16"
                fill="currentColor"
                class="w-4 h-4 transition-colors duration-200"
                :class="{
                  'text-sky-500': activeSort === 'comments',
                  'text-gray-400 hover:text-white': activeSort !== 'comments',
                }"
              >
                <path
                  fill-rule="evenodd"
                  d="M1 8c0-3.43 3.262-6 7-6s7 2.57 7 6-3.262 6-7 6c-.423 0-.838-.032-1.241-.094-.9.574-1.941.948-3.06 1.06a.75.75 0 0 1-.713-1.14c.232-.378.395-.804.469-1.26C1.979 11.486 1 9.86 1 8Z"
                  clip-rule="evenodd"
                />
              </svg>
            </button>
          </div>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('dashboard.filter.shortText') }}</span
          >
        </div>

        <!-- Language picker -->
        <div
          :title="t('dashboard.language.tooltip')"
          class="flex flex-col items-center mb-2 group cursor-pointer"
          @click="openLanguageDialog"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            fill="none"
            viewBox="0 0 24 24"
            stroke-width="2"
            stroke="currentColor"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="m10.5 21 5.25-11.25L21 21m-9-3h7.5M3 5.621a48.474 48.474 0 0 1 6-.371m0 0c1.12 0 2.233.038 3.334.114M9 5.25V3m3.334 2.364C11.176 10.658 7.69 15.08 3 17.502m9.334-12.138c.896.061 1.785.147 2.666.257m-4.589 8.495a18.023 18.023 0 0 1-3.827-5.802"
            />
          </svg>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('dashboard.language.shortText') }}</span
          >
        </div>

        <!-- Transfer ownership -->
        <div
          v-if="isOwner && allOtherUsers.length > 0"
          class="flex flex-col items-center mb-2 group cursor-pointer"
          :title="t('transferOwnership.tooltip')"
          @click="openTransferOwnershipModal"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
          >
            <path
              d="M16.051 12.616a1 1 0 0 1 1.909.024l.737 1.452a1 1 0 0 0 .737.535l1.634.256a1 1 0 0 1 .588 1.806l-1.172 1.168a1 1 0 0 0-.282.866l.259 1.613a1 1 0 0 1-1.541 1.134l-1.465-.75a1 1 0 0 0-.912 0l-1.465.75a1 1 0 0 1-1.539-1.133l.258-1.613a1 1 0 0 0-.282-.866l-1.156-1.153a1 1 0 0 1 .572-1.822l1.633-.256a1 1 0 0 0 .737-.535z"
            />
            <path d="M8 15H7a4 4 0 0 0-4 4v2" />
            <circle cx="10" cy="7" r="4" />
          </svg>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('transferOwnership.shortText') }}</span
          >
        </div>

        <!-- Reclaim ownership-->
        <div
          v-if="isBoardCreator && !isOwner"
          :title="t('transferOwnership.reclaim.tooltip')"
          class="flex flex-col items-center mb-2 group cursor-pointer"
          @click="openReclaimDialog"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
          >
            <path
              class="text-yellow-500"
              d="M16.051 12.616a1 1 0 0 1 1.909.024l.737 1.452a1 1 0 0 0 .737.535l1.634.256a1 1 0 0 1 .588 1.806l-1.172 1.168a1 1 0 0 0-.282.866l.259 1.613a1 1 0 0 1-1.541 1.134l-1.465-.75a1 1 0 0 0-.912 0l-1.465.75a1 1 0 0 1-1.539-1.133l.258-1.613a1 1 0 0 0-.282-.866l-1.156-1.153a1 1 0 0 1 .572-1.822l1.633-.256a1 1 0 0 0 .737-.535z"
            />
            <path d="M8 15H7a4 4 0 0 0-4 4v2" />
            <circle cx="10" cy="7" r="4" />
          </svg>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('transferOwnership.reclaim.shortText') }}</span
          >
        </div>

        <!-- Delete All-->
        <!-- <div
          v-if="isOwner"
          :title="t('dashboard.delete.tooltip')"
          class="flex flex-col items-center mb-2 group cursor-pointer"
          @click="openDeleteAllDialog"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            fill="none"
            viewBox="0 0 24 24"
            stroke-width="1.5"
            stroke="currentColor"
            class="w-8 h-8 mx-auto group-hover:scale-110 transition-transform"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M14.74 9l-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 01-2.244 2.077H8.084a2.25 2.25 0 01-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 00-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 013.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 00-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 00-7.5 0"
            />
          </svg>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('dashboard.delete.shortText') }}</span
          >
        </div> -->

        <!-- Settings -->
        <div
          v-if="isOwner"
          class="relative flex flex-col items-center mb-2 group cursor-pointer"
          :title="t('dashboard.settings.tooltip')"
        >
          <Popover v-if="isOwner">
            <div ref="settingsButtonRef" class="relative w-8">
              <PopoverButton
                as="div"
                class="flex flex-col items-center w-8"
                @click="calcSettingsPopoverPosition"
              >
                <div
                  class="w-8 h-8 flex items-center justify-center group-hover:scale-110 transition-transform"
                >
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke-width="1.25"
                    stroke="currentColor"
                    class="w-8 h-8"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M21.75 6.75a4.5 4.5 0 0 1-4.884 4.484c-1.076-.091-2.264.071-2.95.904l-7.152 8.684a2.548 2.548 0 1 1-3.586-3.586l8.684-7.152c.833-.686.995-1.874.904-2.95a4.5 4.5 0 0 1 6.336-4.486l-3.276 3.276a3.004 3.004 0 0 0 2.25 2.25l3.276-3.276c.256.565.398 1.192.398 1.852Z"
                    />
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M4.867 19.125h.008v.008h-.008v-.008Z"
                    />
                  </svg>
                </div>
                <span
                  class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.75 select-none text-center"
                >
                  {{ t('dashboard.settings.shortText') }}
                </span>
              </PopoverButton>
            </div>
            <teleport to="body">
              <PopoverPanel
                v-slot="{ close }"
                :class="{ fixed: isLeftSidebarSticky, absolute: !isLeftSidebarSticky }"
                class="left-15 top-8 -translate-y-1/2 ml-2 z-61"
                :style="settingsPopoverPanelStyle"
              >
                <div
                  class="flex items-center gap-1 bg-gray-900/95 backdrop-blur-sm border border-gray-700 dark:border-gray-500 rounded-lg p-1.5 shadow-xl whitespace-nowrap"
                >
                  <!-- Lock controls -->
                  <!-- <button
                    v-if="isOwner"
                    :title="
                      !isLocked
                        ? t('dashboard.lock.lockTooltip')
                        : t('dashboard.lock.unlockTooltip')
                    "
                    type="button"
                    class="p-1.5 rounded-md text-gray-400 hover:bg-gray-700 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                    @click="lock"
                  >
                    <svg
                      xmlns="http://www.w3.org/2000/svg"
                      viewBox="0 0 20 20"
                      fill="currentColor"
                      class="w-4 h-4"
                      :class="{ hidden: isLocked }"
                    >
                      <path
                        fill-rule="evenodd"
                        d="M10 1a4.5 4.5 0 0 0-4.5 4.5V9H5a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-6a2 2 0 0 0-2-2h-.5V5.5A4.5 4.5 0 0 0 10 1Zm3 8V5.5a3 3 0 1 0-6 0V9h6Z"
                        clip-rule="evenodd"
                      />
                    </svg>
                    <svg
                      xmlns="http://www.w3.org/2000/svg"
                      viewBox="0 0 20 20"
                      fill="currentColor"
                      class="w-4 h-4"
                      :class="{ hidden: !isLocked }"
                    >
                      <path
                        fill-rule="evenodd"
                        d="M14.5 1A4.5 4.5 0 0 0 10 5.5V9H3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-6a2 2 0 0 0-2-2h-1.5V5.5a3 3 0 1 1 6 0v2.75a.75.75 0 0 0 1.5 0V5.5A4.5 4.5 0 0 0 14.5 1Z"
                        clip-rule="evenodd"
                      />
                    </svg>
                  </button> -->

                  <!-- Delete All -->
                  <button
                    v-if="isOwner"
                    type="button"
                    class="p-1.5 rounded-md text-gray-400 hover:bg-gray-700 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                    :title="t('dashboard.delete.tooltip')"
                    @click="openDeleteAllDialog"
                  >
                    <svg
                      xmlns="http://www.w3.org/2000/svg"
                      viewBox="0 0 20 20"
                      fill="currentColor"
                      class="w-4 h-4"
                    >
                      <path
                        fill-rule="evenodd"
                        d="M8.75 1A2.75 2.75 0 0 0 6 3.75v.443c-.795.077-1.584.176-2.365.298a.75.75 0 1 0 .23 1.482l.149-.022.841 10.518A2.75 2.75 0 0 0 7.596 19h4.807a2.75 2.75 0 0 0 2.742-2.53l.841-10.52.149.023a.75.75 0 0 0 .23-1.482A41.03 41.03 0 0 0 14 4.193V3.75A2.75 2.75 0 0 0 11.25 1h-2.5ZM10 4c.84 0 1.673.025 2.5.075V3.75c0-.69-.56-1.25-1.25-1.25h-2.5c-.69 0-1.25.56-1.25 1.25v.325C8.327 4.025 9.16 4 10 4ZM8.58 7.72a.75.75 0 0 0-1.5.06l.3 7.5a.75.75 0 1 0 1.5-.06l-.3-7.5Zm4.34.06a.75.75 0 1 0-1.5-.06l-.3 7.5a.75.75 0 1 0 1.5.06l.3-7.5Z"
                        clip-rule="evenodd"
                      />
                    </svg>
                  </button>

                  <!-- Offline likes control toggle -->
                  <button
                    v-if="isOwner"
                    type="button"
                    class="p-1.5 rounded-md text-gray-400 hover:bg-gray-700 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                    :title="
                      showOfflineLikesPanel
                        ? t('dashboard.offlineLikes.hidePanelTooltip')
                        : t('dashboard.offlineLikes.showPanelTooltip')
                    "
                    @click="toggleOfflineLikesPanel"
                  >
                    <svg
                      xmlns="http://www.w3.org/2000/svg"
                      viewBox="0 0 20 20"
                      fill="currentColor"
                      class="w-4 h-4"
                    >
                      <path
                        d="M1 8.25a1.25 1.25 0 1 1 2.5 0v7.5a1.25 1.25 0 1 1-2.5 0v-7.5ZM11 3V1.7c0-.268.14-.526.395-.607A2 2 0 0 1 14 3c0 .995-.182 1.948-.514 2.826-.204.54.166 1.174.744 1.174h2.52c1.243 0 2.261 1.01 2.146 2.247a23.864 23.864 0 0 1-1.341 5.974C17.153 16.323 16.072 17 14.9 17h-3.192a3 3 0 0 1-1.341-.317l-2.734-1.366A3 3 0 0 0 6.292 15H5V8h.963c.685 0 1.258-.483 1.612-1.068a4.011 4.011 0 0 1 2.166-1.73c.432-.143.853-.386 1.011-.814.16-.432.248-.9.248-1.388Z"
                      />
                      <line
                        v-if="showOfflineLikesPanel"
                        x1="4"
                        y1="20"
                        x2="20"
                        y2="1"
                        stroke="red"
                        stroke-width="2"
                      />
                      <circle
                        :class="{ 'text-yellow-500': !showOfflineLikesPanel }"
                        cx="5"
                        cy="3"
                        r="2.5"
                        fill="currentColor"
                      />
                    </svg>
                  </button>

                  <!-- Download as JSON -->
                  <button
                    v-if="isOwner"
                    type="button"
                    class="p-1.5 rounded-md text-gray-400 hover:bg-gray-700 hover:text-white transition-colors select-none focus:outline-none cursor-pointer"
                    :title="t('dashboard.download.jsonTooltip')"
                    @click="downloadJson"
                  >
                    <svg
                      xmlns="http://www.w3.org/2000/svg"
                      viewBox="0 0 20 20"
                      fill="currentColor"
                      class="w-4 h-4"
                    >
                      <path
                        d="M10.75 2.75a.75.75 0 0 0-1.5 0v8.614L6.295 8.235a.75.75 0 1 0-1.09 1.03l4.25 4.5a.75.75 0 0 0 1.09 0l4.25-4.5a.75.75 0 0 0-1.09-1.03l-2.955 3.129V2.75Z"
                      />
                      <path
                        d="M3.5 12.75a.75.75 0 0 0-1.5 0v2.5A2.75 2.75 0 0 0 4.75 18h10.5A2.75 2.75 0 0 0 18 15.25v-2.5a.75.75 0 0 0-1.5 0v2.5c0 .69-.56 1.25-1.25 1.25H4.75c-.69 0-1.25-.56-1.25-1.25v-2.5Z"
                      />
                    </svg>
                  </button>

                  <!-- Close button -->
                  <button
                    type="button"
                    class="absolute -top-2 -right-2 w-4 h-4 flex items-center justify-center rounded-full bg-gray-800 border border-gray-600 text-gray-400 hover:bg-gray-700 hover:text-white transition-colors focus:outline-none cursor-pointer shadow-md"
                    @click="close"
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
                      <path d="M18 6 6 18" />
                      <path d="m6 6 12 12" />
                    </svg>
                  </button>
                </div>
              </PopoverPanel>
            </teleport>
          </Popover>

          <!-- <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.75 select-none text-center"
            >{{ t('dashboard.settings.shortText') }}</span
          > -->
        </div>

        <!-- Help docs -->
        <a
          href="https://quickretro.app/guide/dashboard"
          target="_blank"
          rel="noopener noreferrer"
          class="flex flex-col items-center mb-2 group cursor-pointer"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            fill="none"
            viewBox="0 0 24 24"
            stroke-width="1.5"
            stroke="currentColor"
            class="h-8 w-8 mx-auto group-hover:scale-110 transition-transform"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M9.879 7.519c1.171-1.025 3.071-1.025 4.242 0 1.172 1.025 1.172 2.687 0 3.712-.203.179-.43.326-.67.442-.745.361-1.45.999-1.45 1.827v.75M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Zm-9 5.25h.008v.008H12v-.008Z"
            />
          </svg>
          <span
            class="text-[9px] uppercase font-semibold tracking-wider text-gray-300 group-hover:text-white mt-0.5 select-none text-center"
            >{{ t('dashboard.help.shortText') }}</span
          >
        </a>

        <!-- Source -->
        <a href="https://github.com/vijeeshr/quickretro" target="_blank" rel="noopener noreferrer">
          <svg
            viewBox="0 0 24 24"
            aria-hidden="true"
            class="h-8 w-8 mx-auto fill-slate-100 hover:scale-110 transition-transform"
          >
            <path
              fill-rule="evenodd"
              clip-rule="evenodd"
              d="M12 2C6.477 2 2 6.463 2 11.97c0 4.404 2.865 8.14 6.839 9.458.5.092.682-.216.682-.48 0-.236-.008-.864-.013-1.695-2.782.602-3.369-1.337-3.369-1.337-.454-1.151-1.11-1.458-1.11-1.458-.908-.618.069-.606.069-.606 1.003.07 1.531 1.027 1.531 1.027.892 1.524 2.341 1.084 2.91.828.092-.643.35-1.083.636-1.332-2.22-.251-4.555-1.107-4.555-4.927 0-1.088.39-1.979 1.029-2.675-.103-.252-.446-1.266.098-2.638 0 0 .84-.268 2.75 1.022A9.607 9.607 0 0 1 12 6.82c.85.004 1.705.114 2.504.336 1.909-1.29 2.747-1.022 2.747-1.022.546 1.372.202 2.386.1 2.638.64.696 1.028 1.587 1.028 2.675 0 3.83-2.339 4.673-4.566 4.92.359.307.678.915.678 1.846 0 1.332-.012 2.407-.012 2.734 0 .267.18.577.688.48 3.97-1.32 6.833-5.054 6.833-9.458C22 6.463 17.522 2 12 2Z"
            ></path>
          </svg>
        </a>

        <!-- Version Display -->
        <div class="text-[10px] text-center font-mono text-gray-300 select-none">
          v{{ APP_VERSION }}
        </div>
      </div>
    </div>
    <!-- Left Sidebar -->

    <!-- Dashboard Content -->
    <div class="flex-1 min-w-0 min-h-screen overflow-clip">
      <!-- Lock panel -->
      <div
        v-if="isLocked"
        class="sticky top-0 z-51 flex items-center justify-center gap-4 h-10 w-full bg-amber-50/80 dark:bg-amber-900/40 backdrop-blur-md border-b border-amber-200/20 dark:border-amber-800/30 transition-all"
      >
        <div class="flex items-center text-amber-800 dark:text-amber-200 text-sm font-medium">
          <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 20 20"
            fill="currentColor"
            class="w-4 h-4 mr-2 opacity-80"
          >
            <path
              fill-rule="evenodd"
              d="M10 1a4.5 4.5 0 0 0-4.5 4.5V9H5a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-6a2 2 0 0 0-2-2h-.5V5.5A4.5 4.5 0 0 0 10 1Zm3 8V5.5a3 3 0 1 0-6 0V9h6Z"
              clip-rule="evenodd"
            />
          </svg>
          {{ t('dashboard.lock.message') }}
        </div>
        <button
          v-if="isOwner"
          class="text-[10px] uppercase tracking-widest font-bold px-2 py-1 bg-amber-600 hover:bg-amber-700 text-white rounded transition-colors"
          @click="unlock"
        >
          {{ t('dashboard.lock.unlockButton') }}
        </button>
      </div>
      <div
        class="flex flex-1 flex-col md:flex-row h-full min-h-screen bg-gray-100 dark:bg-gray-900 overflow-clip min-w-0"
      >
        <Category
          v-for="column in columns"
          :key="column.id"
          :column="column"
          :width="columnWidthClass"
          :button-highlight="newCardCategory == column.id"
          :anonymous-button-highlight="newAnonymousCardCategory == column.id"
          :editable="isOwner"
          :locked="isLocked"
          :is-drop-target="
            dragTargetColumnId === column.id &&
            dragTargetKey === null &&
            draggingItem !== null &&
            draggingItem.cat !== column.id
          "
          @add-card="add(column.id, false)"
          @add-anonymous-card="add(column.id, true)"
          @category-click="openColumnEditDialog"
          @drag-entered="onColumnDragEntered(column.id)"
          @drag-left="onColumnDragLeft(column.id)"
          @dropped="onColumnDropped(column.id)"
        >
          <NewCard
            v-if="newCardCategory == column.id"
            :category="column.id"
            :nickname="nickname"
            @added="onAdded"
            @invalid-content="onInvalidContent"
            @discard="onDiscard"
            @typing="onTyping"
          />
          <NewAnonymousCard
            v-if="newAnonymousCardCategory == column.id"
            :category="column.id"
            nickname=""
            @added="onAdded"
            @invalid-content="onInvalidContent"
            @discard="onDiscard"
          />
          <template v-for="item in columnItems(column.id)" :key="item.key">
            <Group
              v-if="item.kind === 'group'"
              :id="item.group.id"
              :messages="item.messages"
              :comments="groupComments(item.group)"
              :current-user-nickname="nickname"
              :mask="isMasked"
              :can-manage="isOwner"
              :categories="columns"
              :locked="isLocked"
              :show-offline-likes-panel="false"
              :anonymous-comment="anonymousComment"
              :is-pinned="pinnedGroupIds.has(item.group.id)"
              :is-selected="item.messages.every(card => selectedCardIds.has(card.id))"
              :selected-card-count="selectedCardIds.size"
              :is-dragging="draggingItem?.kind === 'group' && draggingItem.id === item.group.id"
              :is-drop-target="
                dragTargetKey === item.key &&
                draggingItem !== null &&
                !(draggingItem.kind === 'group' && draggingItem.id === item.group.id)
              "
              :class="{
                'bg-white dark:bg-gray-400 opacity-10 z-51 pointer-events-none':
                  isSpotlightOn &&
                  usersWithCards.length > 0 &&
                  !item.messages.some(card => card.byxid === spotlightFor?.byxid),
                'bg-black dark:bg-black border border-gray-200 z-51':
                  isSpotlightOn &&
                  usersWithCards.length > 0 &&
                  item.messages.some(card => card.byxid === spotlightFor?.byxid),
              }"
              @updated="onUpdated"
              @deleted="onDeleted"
              @delete-group="openDeleteGroupDialog"
              @pin-toggled="onPinToggled"
              @select-toggled="onSelectToggled"
              @group-here="onGroupHere"
              @drag-started="onItemDragStarted"
              @drag-entered="onItemDragEntered(item.key)"
              @drag-left="onItemDragLeft(item.key)"
              @dropped="onItemDropped"
              @drag-ended="clearDragState"
              @ungroup="onUngroup"
              @popout="onPopoutGroup"
              @liked="onLiked"
              @category-changed="onGroupCategoryChanged"
              @invalid-content="onInvalidContent"
              @avatar-clicked="showSpotlightFor"
              @comment-added="onCommentAdded"
              @comment-updated="onCommentUpdated"
              @comment-deleted="onCommentDeleted"
              @toggle-anonymous-comment="toggleAnonymousComment"
            />
            <Card
              v-else
              :card="item.card"
              :comments="filterComments(item.card.id)"
              :current-user-nickname="nickname"
              :mask="isMasked"
              :can-manage="isOwner"
              :categories="columns"
              :locked="isLocked"
              :show-offline-likes-panel="showOfflineLikesPanel"
              :anonymous-comment="anonymousComment"
              :is-pinned="pinnedMessageIds.has(item.card.id)"
              :is-selected="selectedCardIds.has(item.card.id)"
              :selected-card-count="selectedCardIds.size"
              :is-dragging="draggingItem?.kind === 'card' && draggingItem.id === item.card.id"
              :is-drop-target="
                dragTargetKey === item.key &&
                draggingItem !== null &&
                !(draggingItem.kind === 'card' && draggingItem.id === item.card.id)
              "
              :class="{
                'bg-white dark:bg-gray-400 opacity-10 z-51 pointer-events-none':
                  isSpotlightOn &&
                  usersWithCards.length > 0 &&
                  item.card.byxid !== spotlightFor?.byxid,
                'bg-black dark:bg-black border border-gray-200 z-51':
                  isSpotlightOn &&
                  usersWithCards.length > 0 &&
                  item.card.byxid === spotlightFor?.byxid,
              }"
              @updated="onUpdated"
              @deleted="onDeleted"
              @liked="onLiked"
              @pin-toggled="onPinToggled"
              @select-toggled="onSelectToggled"
              @group-here="onGroupHere"
              @drag-started="onItemDragStarted"
              @drag-entered="onItemDragEntered(item.key)"
              @drag-left="onItemDragLeft(item.key)"
              @dropped="onItemDropped"
              @drag-ended="clearDragState"
              @category-changed="onCategoryChanged"
              @invalid-content="onInvalidContent"
              @avatar-clicked="showSpotlightFor"
              @discard="notifyForLostMessages({ dueToLock: true })"
              @comment-added="onCommentAdded"
              @comment-updated="onCommentUpdated"
              @comment-deleted="onCommentDeleted"
              @comment-discard="notifyForLostMessages({ dueToLock: true })"
              @comment-invalid-content="onCommentInvalidContent"
              @toggle-anonymous-comment="toggleAnonymousComment"
              @typing="onTyping"
              @offline-likes-changed="onOfflineLikesChanged"
            />
          </template>
        </Category>
      </div>
    </div>
    <!-- Dashboard Content -->

    <!-- Right Sidebar -->
    <div class="w-16 p-4" :class="{ 'sticky top-0 self-start': isRightSidebarSticky }">
      <div ref="rightSidebarContentRef">
        <!-- Current user -->
        <div class="relative w-8 h-8 ml-auto mx-auto mb-4">
          <svg
            v-if="isOwner"
            xmlns="http://www.w3.org/2000/svg"
            fill="currentcolor"
            viewBox="0 0 24 24"
            stroke-width="1"
            stroke="#ffffff"
            class="absolute -top-1 -left-1 w-4 h-4 text-yellow-500 drop-shadow-sm z-10"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321.988l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-.988l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
            />
          </svg>
          <Avatar :name="nickname" class="w-8 h-8" />
          <span
            v-if="myCardsCount > 0"
            class="absolute -top-1 -right-1 bg-red-400 text-white text-xs rounded-full w-4 h-4 flex items-center justify-center select-none"
          >
            {{ myCardsCount }}
          </span>
        </div>
        <!-- Active users -->
        <div
          v-for="onlineUser in onlineUsersCardsStats"
          :key="onlineUser.xid"
          class="relative w-8 h-8 ml-auto mx-auto mb-4"
          :class="{
            'cursor-pointer hover:ring-2 hover:ring-white rounded-full transition': isOwner,
          }"
          @click="openTransferOwnershipModalForUser(onlineUser.xid)"
        >
          <svg
            v-if="onlineUser.isOwner"
            xmlns="http://www.w3.org/2000/svg"
            fill="currentcolor"
            viewBox="0 0 24 24"
            stroke-width="1"
            stroke="#ffffff"
            class="absolute -top-1 -left-1 w-4 h-4 text-yellow-500 drop-shadow-sm z-10"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321.988l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-.988l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
            />
          </svg>
          <AvatarActivity
            :name="onlineUser.nickname"
            :is-typing="typingUsers.has(onlineUser.xid)"
            class="w-8 h-8"
          />
          <span
            v-if="onlineUser.cardsCount > 0"
            class="absolute -top-1 -right-1 bg-red-400 text-white text-xs rounded-full w-4 h-4 flex items-center justify-center select-none"
          >
            {{ onlineUser.cardsCount }}
          </span>
        </div>
        <!-- Inactive users -->
        <template v-if="inactiveUsersCardsStats.length > 0">
          <hr class="my-3 border-gray-300 dark:border-gray-600" />
          <div
            v-for="inactiveUser in inactiveUsersCardsStats"
            :key="inactiveUser.xid"
            class="relative w-8 h-8 ml-auto mx-auto mb-4 opacity-40"
            :class="{
              'cursor-pointer hover:ring-2 hover:ring-white rounded-full transition': isOwner,
            }"
            @click="openTransferOwnershipModalForUser(inactiveUser.xid)"
          >
            <svg
              v-if="inactiveUser.isOwner"
              xmlns="http://www.w3.org/2000/svg"
              fill="currentcolor"
              viewBox="0 0 24 24"
              stroke-width="1"
              stroke="#ffffff"
              class="absolute -top-1 -left-1 w-4 h-4 text-yellow-500 drop-shadow-sm z-10"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321.988l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-.988l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
              />
            </svg>
            <Avatar :name="inactiveUser.nickname" :inactive="true" class="w-8 h-8" />
            <span
              v-if="inactiveUser.cardsCount > 0"
              class="absolute -top-1 -right-1 bg-red-400 text-white text-xs rounded-full w-4 h-4 flex items-center justify-center select-none"
            >
              {{ inactiveUser.cardsCount }}
            </span>
          </div>
        </template>
      </div>
    </div>
    <!-- Right Sidebar -->
  </div>
</template>
