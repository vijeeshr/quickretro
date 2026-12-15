import { computed, onBeforeUnmount, ref } from 'vue'

export interface UseCardDragDropOptions {
  canDrag: () => boolean
  canDrop?: () => boolean
  isDropTarget: () => boolean
  onDragStart: () => void
  onDragEnter: () => void
  onDragLeave: () => void
  onDrop: () => void
  onDragEnd: () => void
}

export function useCardDragDrop(options: UseCardDragDropOptions) {
  const isDragArmed = ref(false)
  const canDrag = computed(() => options.canDrag())
  const canDrop = computed(() => (options.canDrop ? options.canDrop() : options.canDrag()))

  const disarmDrag = () => {
    isDragArmed.value = false
  }

  const armDrag = () => {
    if (!canDrag.value) return
    isDragArmed.value = true
    window.addEventListener('mouseup', disarmDrag, { once: true })
  }

  onBeforeUnmount(() => {
    window.removeEventListener('mouseup', disarmDrag)
  })

  const onDragStart = (event: DragEvent) => {
    if (!canDrag.value || !isDragArmed.value) {
      event.preventDefault()
      return
    }
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move'
      event.dataTransfer.setData('text/plain', 'quickretro-group-drag')
    }
    options.onDragStart()
  }

  const onDragEnter = (event: DragEvent) => {
    if (!canDrop.value) return
    event.preventDefault()
    options.onDragEnter()
  }

  const onDragOver = (event: DragEvent) => {
    if (!canDrop.value) return
    event.preventDefault()
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'move'
    }
    if (!options.isDropTarget()) {
      options.onDragEnter()
    }
  }

  const onDragLeave = (event: DragEvent) => {
    if (!canDrop.value) return
    const currentTarget = event.currentTarget as HTMLElement | null
    const relatedTarget = event.relatedTarget as Node | null
    if (currentTarget && relatedTarget && currentTarget.contains(relatedTarget)) {
      return
    }
    options.onDragLeave()
  }

  const onDrop = (event: DragEvent) => {
    if (!canDrop.value) return
    event.preventDefault()
    event.stopPropagation()
    isDragArmed.value = false
    options.onDrop()
  }

  const onDragEnd = () => {
    isDragArmed.value = false
    options.onDragEnd()
  }

  return {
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
  }
}
