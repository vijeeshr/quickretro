package main

// Store structure - Redis
/*
(KEY)board:{boardId}					(VALUE)board					Board - Redis Hash. The board details. Owned by single user.
(KEY)msg:{messageId}					(VALUE)message					Message - Redis Hash. Useful for fetch/add/update for an individual message.
(KEY)board:msg:{boardId}				(VALUE)[messageIds] 			Board-wise Messages - Redis Set. Useful for fetching list of messages.
(KEY)board:pins:{boardId}				(VALUE)[messageIds] 			Board-wise pinned messages - Redis Set. Useful for fetching list of "pinned" messages.
(KEY)board:cmts:{boardId}      			(VALUE)[commentIds]      		Board-wise Comments - Redis Set. For fetching all comments.
(KEY)msg:likes:{messageId}				(VALUE)[userIds]				Likes - Redis Set. For recording likes/votes for a message.
(KEY)board:user:{boardId}:{userId}		(VALUE)User						User - Redis Hash. User master. Keeping as board specific.
(KEY)board:user:xid:seq:{boardId}		(VALUE)last_xid					Last generated sequential xid for Board - Redis INCR. Used to generate sequential Xids.
(KEY)board:presence:{boardId}			(VALUE)[userIds]				Board-wise Live(Connected) Users - Redis Set.
(KEY)board:users:{boardId}				(VALUE)[userIds]				Board-wise All Users (ever connected) - Redis Set.
(KEY)board:col:{boardId}:{colId}		(VALUE)column					Column - Redis Hash. Column definition for a Board.
(KEY)board:col:{boardId}				(VALUE)[colIds]					Board-wise columns - Redis Set. Just a list of colIds for a board.
(KEY)board:grpmeta:{boardId}:{groupId} 	(VALUE)group					Group - Redis Hash. The group's position and category metadata.
(KEY)board:grp:{boardId}:{groupId}		(VALUE)[messageIds]				A group's message IDs - Redis SET. Lists all messages in a Group.
(KEY)board:grps:{boardId}				(VALUE)[groupIds]				Board-wise groups - Redis Set. Useful for fetching list of groups.
(KEY)board:gpins:{boardId}				(VALUE)[groupIds]				Board-wise pinned groups - Redis SET. Useful for fetching list of "pinned" groups.
*/

// Base prefixes
const (
	keyBoard              = "board:"
	keyBoardMsgs          = "board:msg:"
	keyBoardPinnnedMsgs   = "board:pins:"
	keyBoardPinnedGroups  = "board:gpins:"
	keyBoardCmts          = "board:cmts:"
	keyBoardUsersPresence = "board:presence:"
	keyBoardUsers         = "board:users:"
	keyBoardUser          = "board:user:"
	keyBoardUserXid       = "board:user:xid:seq:"
	keyBoardCols          = "board:col:"
	keyBoardGroups        = "board:grps:"
	keyBoardGroup         = "board:grp:"
	keyBoardGroupMeta     = "board:grpmeta:"
	keyMsg                = "msg:"
	keyMsgLikes           = "msg:likes:"
	keyBoardsList         = "boards:list"
)

// boards:list
// Master list of all created board IDs - Redis SET.
func boardsListKey() string {
	return keyBoardsList
}


// board:{boardId}.
// Board - Redis HASH.
func boardKey(boardId string) string {
	return keyBoard + boardId
}

// board:msg:{boardId}.
// Board-wise Messages - Redis SET.
func boardMsgsKey(boardId string) string {
	return keyBoardMsgs + boardId
}

// board:cmts:{boardId}
// Board-wise Comments - Redis SET.
func boardCmtsKey(boardId string) string {
	return keyBoardCmts + boardId
}

// board:presence:{boardId}.
// Board-wise Live(Connected) users - Redis SET.
func boardUsersPresenceKey(boardId string) string {
	return keyBoardUsersPresence + boardId
}

// board:users:{boardId}.
// Board-wise All Users (ever connected) - Redis SET.
func boardAllUsersKey(boardId string) string {
	return keyBoardUsers + boardId
}

// board:user:xid:seq:{boardId}.
// Key for last generated sequential Xid - Redis INCR.
func boardUserXidKey(boardId string) string {
	return keyBoardUserXid + boardId
}

// board:col:{boardId}.
// Board-wise columns - Redis SET.
func boardColsKey(boardId string) string {
	return keyBoardCols + boardId
}

// msg:{messageId}.
// Message - Redis HASH.
func msgKey(msgId string) string {
	return keyMsg + msgId
}

// msg:likes:{messageId}.
// Likes - Redis SET.
func msgLikesKey(msgId string) string {
	return keyMsgLikes + msgId
}

// board:user:{boardId}:{userId}.
// User - Redis HASH.
func boardUserKey(boardId, userId string) string {
	return keyBoardUser + boardId + ":" + userId
}

// board:col:{boardId}:{colId}.
// Column - Redis HASH.
func boardColKey(boardId, colId string) string {
	return keyBoardCols + boardId + ":" + colId
}

// board:pins:{boardId}.
// Board-wise "pinned" messages - Redis SET.
func boardPinnedMsgsKey(boardId string) string {
	return keyBoardPinnnedMsgs + boardId
}

// board:gpins:{boardId}.
// Board-wise pinned groups - Redis SET.
func boardPinnedGroupsKey(boardId string) string {
	return keyBoardPinnedGroups + boardId
}

// board:grps:{boardId}.
// Board-wise groups - Redis SET.
func boardGroupsKey(boardId string) string {
	return keyBoardGroups + boardId
}

// board:grp:{boardId}:{groupId}.
// A group's message IDs - Redis SET.
func boardGroupKey(boardId, groupId string) string {
	return keyBoardGroup + boardId + ":" + groupId
}

// board:grpmeta:{boardId}:{groupId}.
// A group's placement and category metadata - Redis HASH.
func boardGroupMetaKey(boardId, groupId string) string {
	return keyBoardGroupMeta + boardId + ":" + groupId
}
