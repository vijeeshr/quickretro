export interface CategoryChangeMessage {
  msgId: string
  newCategoryId: string
  oldCategoryId: string
  groupId?: string
}
