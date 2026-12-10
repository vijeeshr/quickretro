package harness

import "encoding/json/jsontext"

// Event represents the WebSocket event structure
type Event struct {
	Type    string         `json:"typ"`
	Payload jsontext.Value `json:"pyl"`
	Raw     jsontext.Value `json:"-"`
}

type RegisterEvent struct{}
type RegisterResponse struct {
	Type                      string            `json:"typ"`
	Xid                       string            `json:"xid"`
	BoardColumns              []*BoardColumn    `json:"columns"`
	Users                     []UserDetails     `json:"users"`
	Messages                  []MessageResponse `json:"messages"`
	Comments                  []MessageResponse `json:"comments"`
	Groups                    []GroupResponse   `json:"groups"`
	Pins                      []string          `json:"pins"`
	GroupPins                 []string          `json:"groupPins"`
	BoardCreatedAtUtcSeconds  int64             `json:"boardCreatedAtUtcSeconds"`
	BoardExpiryTimeUtcSeconds int64             `json:"boardExpiryUtcSeconds"` // Unix Timestamp Seconds
	TimerExpiresInSeconds     uint16            `json:"timerExpiresInSeconds"` // uint16 since we are restricting timer to max 1 hour (3600 seconds)
	BoardMasking              bool              `json:"boardMasking"`
	BoardLock                 bool              `json:"boardLock"`
	IsBoardOwner              bool              `json:"isBoardOwner"`
	IsBoardCreator            bool              `json:"isBoardCreator"`
	ShowWelcomePopup          bool              `json:"showWelcomePopup"`
}
type BoardColumn struct {
	Id        string `redis:"id" json:"id"`
	Text      string `redis:"text" json:"text"`
	Color     string `redis:"color" json:"color"`
	Position  int    `redis:"pos" json:"pos"`
	IsDefault bool   `redis:"isDefault" json:"isDefault"`
}
type UserDetails struct {
	Nickname string `json:"nickname"`
	Xid      string `json:"xid"`
	Active   bool   `json:"active"`
	IsOwner  bool   `json:"isOwner"`
}
type UserJoiningResponse struct {
	Type     string `json:"typ"`
	Nickname string `json:"nickname"`
	Xid      string `json:"xid"`
}
type UserClosingResponse struct {
	Type string `json:"typ"`
	Xid  string `json:"xid"`
}

type MessageEvent struct {
	Id         string `json:"id"`
	ByNickname string `json:"nickname"`
	Content    string `json:"msg"`
	Category   string `json:"cat"`
	ParentId   string `json:"pid"`
	Anonymous  bool   `json:"anon"`
}
type MessageResponse struct {
	Type         string `json:"typ"`
	Id           string `json:"id"`
	ParentId     string `json:"pid"`
	ByXid        string `json:"byxid"`
	ByNickname   string `json:"nickname"`
	Content      string `json:"msg"`
	Category     string `json:"cat"`
	Likes        int64  `json:"likes"`
	Liked        bool   `json:"liked"` // True if receiving user has liked this message.
	Mine         bool   `json:"mine"`
	Anonymous    bool   `json:"anon"`
	OfflineLikes int64  `json:"offline_likes"`
}

type DeleteMessageEvent struct {
	MessageId  string   `json:"msgId"`      // MessageId or CommentId
	CommentIds []string `json:"commentIds"` // Only used when deleting a top-level message i.e. when MessageId represents a message and not a comment.
	GroupId    string   `json:"groupId,omitempty"`
}
type DeleteMessageResponse struct {
	Type         string   `json:"typ"`
	Id           string   `json:"id"`
	UndoGroupIds []string `json:"undoGroupIds,omitempty"`
}

type DeleteAllEvent struct{}
type DeleteAllResponse struct {
	Type string `json:"typ"`
}

type SettingsEvent struct {
	OwnerXid *string `json:"ownerXid,omitempty"`
	Mask     *bool   `json:"mask,omitempty"`
	Lock     *bool   `json:"lock,omitempty"`
}
type SettingsResponse struct {
	Type     string `json:"typ"`
	OwnerXid string `json:"ownerXid"`
	Mask     bool   `json:"mask"`
	Lock     bool   `json:"lock"`
}

type CategoryChangeEvent struct {
	MessageId   string   `json:"msgId"`
	NewCategory string   `json:"newcat"`
	OldCategory string   `json:"oldcat"`
	CommentIds  []string `json:"commentIds"`
}
type CategoryChangeResponse struct {
	Type        string `json:"typ"`
	MessageId   string `json:"id"`
	NewCategory string `json:"newcat"`
}

type LikeMessageEvent struct {
	MessageId    string `json:"msgId"`
	Like         bool   `json:"like"`
	OfflineLikes *int64 `json:"offline_likes,omitempty"`
}
type LikeMessageResponse struct {
	Type         string `json:"typ"`
	Id           string `json:"id"`
	Likes        int64  `json:"likes"`
	Liked        bool   `json:"liked"` // True if receiving user has liked this message.
	OfflineLikes int64  `json:"offline_likes"`
}

type TimerEvent struct {
	ExpiryDurationInSeconds uint16 `json:"expiryDurationInSeconds"`
	Stop                    bool   `json:"stop"`
}
type TimerResponse struct {
	Type             string `json:"typ"`
	ExpiresInSeconds uint16 `json:"expiresInSeconds"`
}

type ColumnsChangeEvent struct {
	Columns []*BoardColumn `json:"columns"`
	// Only columns to add/update are sent. Columns to disable aren't sent explicitly.
}
type ColumnsChangeResponse struct {
	Type         string         `json:"typ"`
	BoardColumns []*BoardColumn `json:"columns"`
}

type BroadcastArgs struct {
	Event Event `json:"event"`
	// Message *Message `json:"message,omitempty"` // simplified
}

type TypedEvent struct{}

type TypedResponse struct {
	Type string `json:"typ"`
	Xid  string `json:"xid"`
}

type PinEvent struct {
	ItemId string `json:"itemId"`
	Pin    bool   `json:"pin"`
}

type PinResponse struct {
	Type string `json:"typ"`
	Id   string `json:"id"`
	Pin  bool   `json:"pin"`
}

type GroupCommand string

const (
	GroupCmdCreate    GroupCommand = "create"
	GroupCmdMerge     GroupCommand = "merge"
	GroupCmdUngroup   GroupCommand = "ungroup"
	GroupCmdPop       GroupCommand = "pop"
	GroupCmdCatChange GroupCommand = "catchange"
	GroupCmdDelete    GroupCommand = "del"
)

type GroupEvent struct {
	Cmd          GroupCommand `json:"cmd"`
	Id           string       `json:"id"`
	MessageId    string       `json:"msgId,omitempty"`
	MessageIds   []string     `json:"messageIds,omitempty"`
	GroupIds     []string     `json:"groupIds,omitempty"`
	Category     string       `json:"cat,omitempty"`
	Position     int          `json:"pos,omitempty"`
	UndoGroupIds []string     `json:"undoGroupIds,omitempty"`
}

type GroupResponse struct {
	Type         string       `json:"typ"`
	Cmd          GroupCommand `json:"cmd,omitempty"`
	Id           string       `json:"id"`
	MessageIds   []string     `json:"msgIds"`
	UndoGroupIds []string     `json:"undoGroupIds"`
	Category     string       `json:"cat"`
	Position     int          `json:"pos"`
}
