import { BoardColumn } from './BoardColumn'
import { OnlineUser } from './OnlineUser'

export interface EventRequest<T> {
  typ: string
  pyl: T
}

export type RegisterEvent = Record<string, never>

export interface SettingsEvent {
  ownerXid?: string
  mask?: boolean
  lock?: boolean
}

export interface SaveMessageEvent {
  id: string
  nickname: string
  msg: string
  cat: string
  anon: boolean
  pid: string
}

export interface LikeMessageEvent {
  msgId: string
  like: boolean
  offline_likes?: number
}

export interface PinMessageEvent {
  msgId: string
  pin: boolean
}

export interface GroupPinEvent {
  groupId: string
  pin: boolean
}

export interface DeleteMessageEvent {
  msgId: string
  commentIds: string[]
  groupId?: string
}

export type GroupCommand = 'create' | 'merge' | 'ungroup' | 'pop' | 'catchange'

export interface GroupEvent {
  cmd: GroupCommand
  id: string
  msgId?: string
  messageIds?: string[]
  groupIds?: string[]
  cat?: string
  pos?: number
  undoGroupIds?: string[]
}

export type DeleteAllEvent = Record<string, never>

export interface CategoryChangeEvent {
  msgId: string
  commentIds: string[]
  newcat: string
  oldcat: string
  groupId?: string
}

export interface TimerEvent {
  expiryDurationInSeconds: number
  stop: boolean
}

export interface ColumnsChangeEvent {
  columns: BoardColumn[]
}

export type TypedEvent = Record<string, never>

export interface RegisterResponse {
  typ: 'reg'
  boardName: string
  boardTeam: string
  columns: BoardColumn[]
  boardStatus: string
  xid: string
  boardMasking: boolean
  boardLock: boolean
  isBoardOwner: boolean
  isBoardCreator: boolean
  mine: boolean
  users: OnlineUser[]
  messages: MessageResponse[]
  comments: MessageResponse[]
  groups: GroupResponse[]
  pins: string[]
  groupPins: string[]
  timerExpiresInSeconds: number
  boardExpiryUtcSeconds: number // Unix Timestamp Seconds
  boardCreatedAtUtcSeconds: number // Unix Timestamp Seconds
  showWelcomePopup: boolean
}

export interface UserJoiningResponse {
  typ: 'joining'
  nickname: string
  xid: string
}

export interface UserClosingResponse {
  typ: 'closing'
  xid: string
}

export interface SettingsResponse {
  typ: 'set'
  ownerXid: string
  mask: boolean
  lock: boolean
}

export interface MessageResponse {
  typ: 'msg'
  id: string
  byxid: string
  nickname: string
  msg: string
  cat: string
  likes: number
  liked: boolean
  mine: boolean
  anon: boolean
  pid: string
  offline_likes: number
}

export interface LikeMessageResponse {
  typ: 'like'
  id: string
  likes: number
  liked: boolean
  offline_likes: number
}

export interface PinMessageResponse {
  typ: 'pin'
  id: string
  pin: boolean
}

export interface GroupPinResponse {
  typ: 'gpin'
  id: string
  pin: boolean
}

export interface DeleteMessageResponse {
  typ: 'del'
  id: string
  undoGroupIds?: string[]
}

export interface GroupResponse {
  typ: 'grp'
  id: string
  msgIds: string[]
  undoGroupIds: string[]
  cat: string
  pos: number
}

export interface DeleteAllResponse {
  typ: 'delall'
}

export interface CategoryChangeResponse {
  typ: 'catchng'
  id: string
  newcat: string
  groupId?: string //TODO: Check if this is needed.
}

export interface TimerResponse {
  typ: 'timer'
  expiresInSeconds: number
}

export interface ColumnsChangeResponse {
  typ: 'colreset'
  columns: BoardColumn[]
}

export interface TypedResponse {
  typ: 't'
  xid: string
}

export type SocketResponse =
  | RegisterResponse
  | SettingsResponse
  | MessageResponse
  | LikeMessageResponse
  | PinMessageResponse
  | GroupPinResponse
  | DeleteMessageResponse
  | GroupResponse
  | DeleteAllResponse
  | CategoryChangeResponse
  | UserJoiningResponse
  | UserClosingResponse
  | TimerResponse
  | ColumnsChangeResponse
  | TypedResponse

export function toSocketResponse(json: unknown): SocketResponse | null {
  const obj = json as Record<string, unknown>
  if (obj && obj.typ) {
    switch (obj.typ) {
      case 'reg':
        return obj as unknown as RegisterResponse
      case 'set':
        return obj as unknown as SettingsResponse
      case 'msg':
        return obj as unknown as MessageResponse
      case 'like':
        return obj as unknown as LikeMessageResponse
      case 'pin':
        return obj as unknown as PinMessageResponse
      case 'gpin':
        return obj as unknown as GroupPinResponse
      case 'del':
        return obj as unknown as DeleteMessageResponse
      case 'grp':
        return obj as unknown as GroupResponse
      case 'delall':
        return obj as unknown as DeleteAllResponse
      case 'catchng':
        return obj as unknown as CategoryChangeResponse
      case 'joining':
        return obj as unknown as UserJoiningResponse
      case 'closing':
        return obj as unknown as UserClosingResponse
      case 'timer':
        return obj as unknown as TimerResponse
      case 'colreset':
        return obj as unknown as ColumnsChangeResponse
      case 't':
        return obj as unknown as TypedResponse
      // const data: MaskResponse = json
      // return data

      // return {
      //     typ: 'reg',
      //     boardName: json.boardName,
      //     boardTeam: json.boardTeam,
      //     boardStatus: json.boardStatus,
      //     boardMasking: json.boardMasking,
      //     isBoardOwner: json.isBoardOwner,
      //     user: json.user as UserDetails,
      // } as RegisterResponse
      default:
        return null // Handle unknown "typ" values as needed
    }
  }

  return null
}
