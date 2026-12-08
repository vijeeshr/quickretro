package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"log/slog"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// Group is the persisted representation of a card group. MessageIds are held
// in a Redis set; metadata preserves the category and initial position.
type Group struct {
	Id         string
	MessageIds []string
	Category   string
	Position   int
}

func (g Group) Response(undoGroupIds ...string) GroupResponse {
	if undoGroupIds == nil {
		undoGroupIds = []string{}
	}
	return GroupResponse{
		Type:         "grp",
		Id:           g.Id,
		MessageIds:   g.MessageIds,
		UndoGroupIds: undoGroupIds,
		Category:     g.Category,
		Position:     g.Position,
	}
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

func (p *GroupEvent) Handle(e *Event, h *Hub) {
	b, ok := h.redis.GetBoard(e.Group)
	if !ok {
		slog.Warn("Cannot find board when handling GroupEvent", "board", e.Group)
		return
	}
	if b.Lock {
		slog.Warn("Cannot perform group action in read-only board", "board", e.Group, "cmd", p.Cmd)
		return
	}
	if b.Owner != e.By {
		slog.Warn("Non-owner cannot perform group action", "board", e.Group, "user", e.By, "cmd", p.Cmd)
		return
	}
	if p.Id == "" || len(p.Id) > MaxIdSizeBytes {
		slog.Warn("Invalid group event: missing or oversized group ID", "board", e.Group, "groupId", p.Id, "cmd", p.Cmd)
		return
	}

	switch p.Cmd {
	case GroupCmdCreate:
		p.handleCreate(e, h)
	case GroupCmdMerge:
		p.handleMerge(e, h)
	case GroupCmdUngroup:
		p.handleUngroup(e, h)
	case GroupCmdPop:
		p.handlePop(e, h)
	case GroupCmdCatChange:
		p.handleCatChange(e, h)
	case GroupCmdDelete:
		p.handleDelete(e, h)
	case "":
		// Backward compatibility: infer from messageIds
		if len(p.MessageIds) == 0 {
			p.handleUngroup(e, h)
		} else {
			p.handleCreate(e, h)
		}
	default:
		slog.Warn("Unknown group command in GroupEvent", "cmd", p.Cmd, "groupId", p.Id)
	}
}

func (p *GroupEvent) handleCreate(e *Event, h *Hub) {
	if p.Position < 0 {
		slog.Warn("Invalid position in group create event", "board", e.Group, "groupId", p.Id, "pos", p.Position)
		return
	}
	if p.Category == "" || !h.redis.IsBoardColumnActive(e.Group, p.Category) {
		slog.Warn("Invalid category in group create event", "board", e.Group, "groupId", p.Id, "category", p.Category)
		return
	}
	if len(p.MessageIds) < 2 {
		slog.Warn("Group create event requires at least 2 messages", "board", e.Group, "groupId", p.Id, "count", len(p.MessageIds))
		return
	}

	seenMessageIds := make(map[string]struct{}, len(p.MessageIds))
	for _, messageId := range p.MessageIds {
		if messageId == "" || len(messageId) > MaxIdSizeBytes {
			slog.Warn("Invalid message ID in group create", "groupId", p.Id, "messageId", messageId)
			return
		}
		if _, exists := seenMessageIds[messageId]; exists {
			slog.Warn("Duplicate message ID in group create", "groupId", p.Id, "messageId", messageId)
			return
		}
		seenMessageIds[messageId] = struct{}{}

		message, exists := h.redis.GetMessage(messageId)
		if !exists || message.Group != e.Group || !isMessage(message) {
			slog.Warn("Group create contains missing, foreign, or comment message", "groupId", p.Id, "messageId", messageId)
			return
		}
	}

	undoGroupIds := make([]string, 0, len(p.GroupIds))
	seenGroupIds := make(map[string]struct{}, len(p.GroupIds))
	for _, groupId := range p.GroupIds {
		if groupId == "" || len(groupId) > MaxIdSizeBytes || groupId == p.Id {
			continue
		}
		if _, exists := seenGroupIds[groupId]; !exists {
			seenGroupIds[groupId] = struct{}{}
			undoGroupIds = append(undoGroupIds, groupId)
		}
	}

	group, ok := h.redis.SaveGroup(e.Group, Group{
		Id:         p.Id,
		MessageIds: p.MessageIds,
		Category:   p.Category,
		Position:   p.Position,
	}, undoGroupIds)
	if !ok {
		return
	}
	if !h.redis.UpdateGroupMessageCategories(e.Group, group.Category, group.MessageIds) {
		return
	}

	p.Category = group.Category
	p.Position = group.Position
	p.MessageIds = group.MessageIds
	p.UndoGroupIds = undoGroupIds
	p.publish(e, h)
}

func (p *GroupEvent) handleMerge(e *Event, h *Hub) {
	meta, exists := h.redis.GetGroupMetadata(e.Group, p.Id)
	if !exists {
		slog.Warn("Cannot merge into non-existent group", "board", e.Group, "groupId", p.Id)
		return
	}

	// Target category is the existing group's category unless explicitly overridden
	category := meta.Category
	if p.Category != "" && h.redis.IsBoardColumnActive(e.Group, p.Category) {
		category = p.Category
	}

	undoGroupIds := make([]string, 0, len(p.GroupIds))
	seenGroupIds := make(map[string]struct{}, len(p.GroupIds))
	for _, groupId := range p.GroupIds {
		if groupId == "" || len(groupId) > MaxIdSizeBytes || groupId == p.Id {
			continue
		}
		if _, exists := seenGroupIds[groupId]; !exists {
			seenGroupIds[groupId] = struct{}{}
			undoGroupIds = append(undoGroupIds, groupId)
		}
	}

	// Collect existing messages in target group
	existingIds, _ := h.redis.GetGroupMessageIds(e.Group, p.Id)

	// Combine all message IDs
	seenMessageIds := make(map[string]struct{}, len(existingIds)+len(p.MessageIds))
	combinedMessageIds := make([]string, 0, len(existingIds)+len(p.MessageIds))

	for _, id := range existingIds {
		if _, exists := seenMessageIds[id]; !exists {
			seenMessageIds[id] = struct{}{}
			combinedMessageIds = append(combinedMessageIds, id)
		}
	}
	for _, id := range p.MessageIds {
		if id == "" || len(id) > MaxIdSizeBytes {
			continue
		}
		if _, exists := seenMessageIds[id]; !exists {
			seenMessageIds[id] = struct{}{}
			combinedMessageIds = append(combinedMessageIds, id)
		}
	}

	// Also pull in any message IDs from merged/undone groups if client didn't flatten them
	for _, undoId := range undoGroupIds {
		oldIds, ok := h.redis.GetGroupMessageIds(e.Group, undoId)
		if ok {
			for _, id := range oldIds {
				if _, exists := seenMessageIds[id]; !exists {
					seenMessageIds[id] = struct{}{}
					combinedMessageIds = append(combinedMessageIds, id)
				}
			}
		}
	}

	// Validate all messages
	for _, messageId := range combinedMessageIds {
		message, exists := h.redis.GetMessage(messageId)
		if !exists || message.Group != e.Group || !isMessage(message) {
			slog.Warn("Group merge contains missing, foreign, or comment message", "groupId", p.Id, "messageId", messageId)
			return
		}
	}

	if len(combinedMessageIds) < 2 {
		slog.Warn("Group merge requires at least 2 messages", "board", e.Group, "groupId", p.Id, "count", len(combinedMessageIds))
		return
	}

	group, ok := h.redis.SaveGroup(e.Group, Group{
		Id:         p.Id,
		MessageIds: combinedMessageIds,
		Category:   category,
		Position:   meta.Position,
	}, undoGroupIds)
	if !ok {
		return
	}
	if !h.redis.UpdateGroupMessageCategories(e.Group, group.Category, group.MessageIds) {
		return
	}

	p.Category = group.Category
	p.Position = group.Position
	p.MessageIds = group.MessageIds
	p.UndoGroupIds = undoGroupIds
	p.publish(e, h)
}

func (p *GroupEvent) handleUngroup(e *Event, h *Hub) {
	meta, exists := h.redis.GetGroupMetadata(e.Group, p.Id)
	if !exists {
		slog.Warn("Cannot ungroup missing group", "board", e.Group, "groupId", p.Id)
		return
	}

	if !h.redis.DeleteGroup(e.Group, p.Id) {
		return
	}

	p.Category = meta.Category
	p.Position = meta.Position
	p.MessageIds = []string{}
	p.UndoGroupIds = []string{p.Id}
	p.publish(e, h)
}

func (p *GroupEvent) handlePop(e *Event, h *Hub) {
	if p.MessageId == "" || len(p.MessageId) > MaxIdSizeBytes {
		slog.Warn("Invalid message ID in group pop event", "board", e.Group, "groupId", p.Id, "msgId", p.MessageId)
		return
	}

	meta, exists := h.redis.GetGroupMetadata(e.Group, p.Id)
	if !exists {
		slog.Warn("Cannot pop message from missing group", "board", e.Group, "groupId", p.Id)
		return
	}

	removed, emptied := h.redis.RemoveMessageFromGroup(e.Group, p.Id, p.MessageId)
	if !removed {
		return
	}

	p.Category = meta.Category
	p.Position = meta.Position

	if emptied {
		// Group dissolved because <= 1 message remained
		p.MessageIds = []string{}
		p.UndoGroupIds = []string{p.Id}
	} else {
		// Group remains with 2+ messages
		remainingIds, ok := h.redis.GetGroupMessageIds(e.Group, p.Id)
		if !ok {
			return
		}
		p.MessageIds = remainingIds
		p.UndoGroupIds = []string{}
	}

	p.publish(e, h)
}

func (p *GroupEvent) handleCatChange(e *Event, h *Hub) {
	if p.Category == "" || !h.redis.IsBoardColumnActive(e.Group, p.Category) {
		slog.Warn("Invalid category in group catchange event", "board", e.Group, "groupId", p.Id, "cat", p.Category)
		return
	}

	meta, exists := h.redis.GetGroupMetadata(e.Group, p.Id)
	if !exists {
		slog.Warn("Cannot change category of missing group", "board", e.Group, "groupId", p.Id)
		return
	}

	messageIds, ok := h.redis.GetGroupMessageIds(e.Group, p.Id)
	if !ok || len(messageIds) == 0 {
		return
	}

	if !h.redis.UpdateGroupCategory(e.Group, p.Id, p.Category) {
		return
	}
	if !h.redis.UpdateGroupMessageCategories(e.Group, p.Category, messageIds) {
		return
	}

	p.Position = meta.Position
	p.MessageIds = messageIds
	p.UndoGroupIds = []string{}
	p.publish(e, h)
}

func (p *GroupEvent) handleDelete(e *Event, h *Hub) {
	meta, exists := h.redis.GetGroupMetadata(e.Group, p.Id)
	if !exists {
		slog.Warn("Cannot delete missing group", "board", e.Group, "groupId", p.Id)
		return
	}

	messageIds, ok := h.redis.GetGroupMessageIds(e.Group, p.Id)
	if !ok {
		return
	}

	if !h.redis.DeleteGroupWithMessages(e.Group, p.Id, messageIds) {
		return
	}

	p.Category = meta.Category
	p.Position = meta.Position
	p.MessageIds = messageIds // This is more like UndoMessageIds in this case
	p.UndoGroupIds = []string{p.Id}
	p.publish(e, h)
}

func (p *GroupEvent) publish(e *Event, h *Hub) {
	payload, err := json.Marshal(p)
	if err != nil {
		slog.Error("Failed to marshal group event for broadcast", "groupId", p.Id, "err", err)
		return
	}
	e.Payload = jsontext.Value(payload)
	h.redis.Publish(e.Group, &BroadcastArgs{Event: e})
}

func (p *GroupEvent) Broadcast(e *Event, _ *Message, h *Hub) {
	undoGroupIds := p.UndoGroupIds
	if undoGroupIds == nil {
		undoGroupIds = []string{}
	}
	messageIds := p.MessageIds
	if messageIds == nil {
		messageIds = []string{}
	}
	response := GroupResponse{
		Type:         "grp",
		Cmd:          p.Cmd,
		Id:           p.Id,
		MessageIds:   messageIds,
		UndoGroupIds: undoGroupIds,
		Category:     p.Category,
		Position:     p.Position,
	}
	clients := h.clients[e.Group]
	for client := range clients {
		select {
		case client.send <- response:
		default:
			client.hub.unregister <- client
		}
	}
}
func (c *RedisConnector) SaveGroup(boardId string, group Group, undoGroupIds []string) (Group, bool) {
	meta, exists := c.GetGroupMetadata(boardId, group.Id)
	if exists {
		// A group keeps its initial UI-provided placement while its category and
		// members may be edited later.
		group.Position = meta.Position
	}

	groupsKey := boardGroupsKey(boardId)
	groupKey := boardGroupKey(boardId, group.Id)
	metaKey := boardGroupMetaKey(boardId, group.Id)
	_, err := c.client.Pipelined(c.ctx, func(pipe redis.Pipeliner) error {
		for _, oldGroupId := range undoGroupIds {
			pipe.Del(c.ctx, boardGroupKey(boardId, oldGroupId), boardGroupMetaKey(boardId, oldGroupId))
			pipe.SRem(c.ctx, groupsKey, oldGroupId)
			pipe.SRem(c.ctx, boardPinnedGroupsKey(boardId), oldGroupId)
		}

		pipe.Del(c.ctx, groupKey)
		pipe.SAdd(c.ctx, groupKey, group.MessageIds)
		pipe.Expire(c.ctx, groupKey, c.timeToLive)
		pipe.SAdd(c.ctx, groupsKey, group.Id)
		pipe.Expire(c.ctx, groupsKey, c.timeToLive)
		if !exists {
			pipe.HSet(c.ctx, metaKey, "id", group.Id, "pos", group.Position)
		}
		pipe.HSet(c.ctx, metaKey, "cat", group.Category)
		pipe.Expire(c.ctx, metaKey, c.timeToLive)
		return nil
	})
	if err != nil {
		slog.Error("Failed to save group", "board", boardId, "groupId", group.Id, "err", err)
		return Group{}, false
	}
	return group, true
}

// UpdateGroupMessageCategories keeps every card in a group (and its associated
// comments) in the group's category.
func (c *RedisConnector) UpdateGroupMessageCategories(boardId, category string, messageIds []string) bool {
	if len(messageIds) == 0 {
		return true
	}

	commentIds, ok := c.getCommentIdsForMessages(boardId, messageIds)
	if !ok {
		return false
	}

	_, err := c.client.Pipelined(c.ctx, func(pipe redis.Pipeliner) error {
		for _, messageId := range messageIds {
			pipe.HSet(c.ctx, msgKey(messageId), "category", category)
		}
		for _, commentId := range commentIds {
			pipe.HSet(c.ctx, msgKey(commentId), "category", category)
		}
		return nil
	})
	if err != nil {
		slog.Error("Failed to update grouped message categories", "board", boardId, "category", category, "messageIds", messageIds, "err", err)
		return false
	}
	return true
}

// Todo: Move to redis.go
func (c *RedisConnector) getCommentIdsForMessages(boardId string, messageIds []string) ([]string, bool) {
	allCommentIds, err := c.client.SMembers(c.ctx, boardCmtsKey(boardId)).Result()
	if err != nil {
		slog.Error("Failed getting board comment IDs from Redis", "board", boardId, "err", err)
		return nil, false
	}
	if len(allCommentIds) == 0 {
		return nil, true
	}

	comments, ok := c.GetMessagesByIds(allCommentIds, boardId)
	if !ok {
		return nil, false
	}

	messageIdSet := make(map[string]struct{}, len(messageIds))
	for _, id := range messageIds {
		messageIdSet[id] = struct{}{}
	}

	var matched []string
	for _, comment := range comments {
		if _, exists := messageIdSet[comment.ParentId]; exists {
			matched = append(matched, comment.Id)
		}
	}
	return matched, true
}

func (c *RedisConnector) DeleteGroup(boardId, groupId string) bool {
	_, err := c.client.Pipelined(c.ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(c.ctx, boardGroupKey(boardId, groupId), boardGroupMetaKey(boardId, groupId))
		pipe.SRem(c.ctx, boardGroupsKey(boardId), groupId)
		pipe.SRem(c.ctx, boardPinnedGroupsKey(boardId), groupId)
		return nil
	})
	if err != nil {
		slog.Error("Failed to delete group", "board", boardId, "groupId", groupId, "err", err)
		return false
	}
	return true
}

func (c *RedisConnector) DeleteGroupWithMessages(boardId, groupId string, messageIds []string) bool {
	var commentIds []string
	if len(messageIds) > 0 {
		var ok bool
		commentIds, ok = c.getCommentIdsForMessages(boardId, messageIds)
		if !ok {
			return false
		}
	}

	pinsKey := boardPinnedMsgsKey(boardId)
	messagesKey := boardMsgsKey(boardId)
	commentsKey := boardCmtsKey(boardId)

	_, err := c.client.Pipelined(c.ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(c.ctx, boardGroupKey(boardId, groupId), boardGroupMetaKey(boardId, groupId))
		pipe.SRem(c.ctx, boardGroupsKey(boardId), groupId)
		pipe.SRem(c.ctx, boardPinnedGroupsKey(boardId), groupId)

		for _, msgId := range messageIds {
			pipe.Del(c.ctx, msgKey(msgId), msgLikesKey(msgId))
			pipe.SRem(c.ctx, pinsKey, msgId)
			pipe.SRem(c.ctx, messagesKey, msgId)
		}
		for _, cid := range commentIds {
			pipe.Del(c.ctx, msgKey(cid))
			pipe.SRem(c.ctx, commentsKey, cid)
		}
		return nil
	})
	if err != nil {
		slog.Error("Failed to delete group and its messages", "board", boardId, "groupId", groupId, "err", err)
		return false
	}
	return true
}

func (c *RedisConnector) IsMessageInGroup(boardId, groupId, messageId string) (bool, bool) {
	member, err := c.client.SIsMember(c.ctx, boardGroupKey(boardId, groupId), messageId).Result()
	if err != nil {
		slog.Error("Failed to check group membership", "board", boardId, "groupId", groupId, "messageId", messageId, "err", err)
		return false, false
	}
	return member, true
}

func (c *RedisConnector) UpdateGroupCategory(boardId, groupId, category string) bool {
	if _, err := c.client.HSet(c.ctx, boardGroupMetaKey(boardId, groupId), "cat", category).Result(); err != nil {
		slog.Error("Failed to update group category", "board", boardId, "groupId", groupId, "err", err)
		return false
	}
	return true
}

func (c *RedisConnector) RemoveMessageFromGroup(boardId, groupId, messageId string) (bool, bool) {
	groupKey := boardGroupKey(boardId, groupId)
	removed, err := c.client.SRem(c.ctx, groupKey, messageId).Result()
	if err != nil {
		slog.Error("Failed to remove message from group", "board", boardId, "groupId", groupId, "messageId", messageId, "err", err)
		return false, false
	}
	if removed == 0 {
		return true, false
	}
	remaining, err := c.client.SCard(c.ctx, groupKey).Result()
	if err != nil {
		slog.Error("Failed to count group messages", "board", boardId, "groupId", groupId, "err", err)
		return false, false
	}
	// A group represents two or more cards. Once deletion leaves zero or one,
	// remove the group and let the remaining card render normally.
	if remaining > 1 {
		return true, false
	}
	return c.DeleteGroup(boardId, groupId), true
}

func (c *RedisConnector) GetGroups(boardId string) ([]Group, bool) {
	groupIds, err := c.client.SMembers(c.ctx, boardGroupsKey(boardId)).Result()
	if err != nil {
		slog.Error("Failed to list groups", "board", boardId, "err", err)
		return nil, false
	}
	groups := make([]Group, 0, len(groupIds))
	for _, groupId := range groupIds {
		group, ok := c.GetGroupMetadata(boardId, groupId)
		if !ok {
			continue
		}
		messageIds, err := c.client.SMembers(c.ctx, boardGroupKey(boardId, groupId)).Result()
		if err != nil || len(messageIds) == 0 {
			continue
		}
		group.MessageIds = messageIds
		groups = append(groups, *group)
	}
	return groups, true
}

func (c *RedisConnector) GetGroupMetadata(boardId, groupId string) (*Group, bool) {
	fields, err := c.client.HGetAll(c.ctx, boardGroupMetaKey(boardId, groupId)).Result()
	if err != nil || fields["id"] == "" {
		return nil, false
	}
	position, err := strconv.Atoi(fields["pos"])
	if err != nil {
		return nil, false
	}
	return &Group{Id: fields["id"], Category: fields["cat"], Position: position}, true
}

func (c *RedisConnector) GetGroupMessageIds(boardId, groupId string) ([]string, bool) {
	messageIds, err := c.client.SMembers(c.ctx, boardGroupKey(boardId, groupId)).Result()
	if err != nil {
		slog.Error("Failed to get group message IDs", "board", boardId, "groupId", groupId, "err", err)
		return nil, false
	}
	return messageIds, true
}
