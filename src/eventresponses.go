package main

type UserDetails struct {
	Nickname string `json:"nickname"`
	Xid      string `json:"xid"`
	Active   bool   `json:"active"`
	IsOwner  bool   `json:"isOwner"`
}

type RegisterResponse struct {
	Type                      string            `json:"typ"`
	BoardName                 string            `json:"boardName"`
	BoardTeam                 string            `json:"boardTeam"`
	BoardStatus               string            `json:"boardStatus"`
	Xid                       string            `json:"xid"`
	BoardColumns              []*BoardColumn    `json:"columns"` // Using same BoardColumn struct that is used for request and redis store. Todo - refactor later.
	Users                     []UserDetails     `json:"users"`
	Messages                  []MessageResponse `json:"messages"` // Todo: Change to *MessageResponse
	Comments                  []MessageResponse `json:"comments"` // Todo: Change to *MessageResponse
	Groups                    []GroupResponse   `json:"groups"`
	Pins                      []string          `json:"pins"`      // Pinned list of messageIds
	GroupPins                 []string          `json:"groupPins"` // Pinned list of groupIds
	BoardCreatedAtUtcSeconds  int64             `json:"boardCreatedAtUtcSeconds"`
	BoardExpiryTimeUtcSeconds int64             `json:"boardExpiryUtcSeconds"` // Unix Timestamp Seconds
	TimerExpiresInSeconds     uint16            `json:"timerExpiresInSeconds"` // uint16 since we are restricting timer to max 1 hour (3600 seconds)
	BoardMasking              bool              `json:"boardMasking"`
	BoardLock                 bool              `json:"boardLock"`
	IsBoardOwner              bool              `json:"isBoardOwner"`
	IsBoardCreator            bool              `json:"isBoardCreator"`
	ShowWelcomePopup          bool              `json:"showWelcomePopup"`
	// Mine                      bool              `json:"mine"`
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

type SettingsResponse struct {
	Type     string `json:"typ"`
	OwnerXid string `json:"ownerXid"`
	Mask     bool   `json:"mask"`
	Lock     bool   `json:"lock"`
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

type PinMessageResponse struct {
	Type string `json:"typ"`
	Id   string `json:"id"`
	Pin  bool   `json:"pin"`
}

type GroupPinResponse struct {
	Type string `json:"typ"`
	Id   string `json:"id"`
	Pin  bool   `json:"pin"`
}

type LikeMessageResponse struct {
	Type         string `json:"typ"`
	Id           string `json:"id"`
	Likes        int64  `json:"likes"`
	Liked        bool   `json:"liked"` // True if receiving user has liked this message.
	OfflineLikes int64  `json:"offline_likes"`
}

type DeleteMessageResponse struct {
	Type         string   `json:"typ"`
	Id           string   `json:"id"`
	UndoGroupIds []string `json:"undoGroupIds,omitempty"`
}

type GroupResponse struct {
	Type         string   `json:"typ"`
	Id           string   `json:"id"`
	MessageIds   []string `json:"msgIds"`
	UndoGroupIds []string `json:"undoGroupIds"`
	Category     string   `json:"cat"`
	Position     int      `json:"pos"`
}

type DeleteAllResponse struct {
	Type string `json:"typ"`
}

type CategoryChangeResponse struct {
	Type        string `json:"typ"`
	MessageId   string `json:"id"`
	NewCategory string `json:"newcat"`
	GroupId     string `json:"groupId,omitempty"`
}

type TimerResponse struct {
	Type             string `json:"typ"`
	ExpiresInSeconds uint16 `json:"expiresInSeconds"`
}

type ColumnsChangeResponse struct {
	Type         string         `json:"typ"`
	BoardColumns []*BoardColumn `json:"columns"` // Using same BoardColumn struct that is used for request and redis store. Todo - refactor later.
}

type TypedResponse struct {
	Type string `json:"typ"`
	Xid  string `json:"xid"`
}
