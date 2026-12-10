package scenarios

import (
	"e2e_tests/harness"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGrouping(t *testing.T) {
	_, userA, userB, _ := harness.SetupTest(t, true)

	// Create messages across two columns and a comment on one of them
	msg1Id := fmt.Sprintf("msg1-%d-%s", time.Now().UnixNano(), userA.Id)
	msg2Id := fmt.Sprintf("msg2-%d-%s", time.Now().UnixNano(), userB.Id)
	msg3Id := fmt.Sprintf("msg3-%d-%s", time.Now().UnixNano(), userB.Id)
	msg4Id := fmt.Sprintf("msg4-%d-%s", time.Now().UnixNano(), userA.Id)
	msg5Id := fmt.Sprintf("msg5-%d-%s", time.Now().UnixNano(), userA.Id)
	msg6Id := fmt.Sprintf("msg6-%d-%s", time.Now().UnixNano(), userA.Id)
	cmt1Id := fmt.Sprintf("cmt1-%d-%s", time.Now().UnixNano(), userB.Id)

	require.NoError(t, userA.SendMessage(msg1Id, "Card 1 in col01", "col01"))
	require.NoError(t, userB.SendMessage(msg2Id, "Card 2 in col02", "col02"))
	require.NoError(t, userB.SendMessage(msg3Id, "Card 3 in col01", "col01"))
	require.NoError(t, userA.SendMessage(msg4Id, "Card 4 in col01", "col01"))
	require.NoError(t, userA.SendMessage(msg5Id, "Card 5 in col02", "col02"))
	require.NoError(t, userA.SendMessage(msg6Id, "Card 6 in col02", "col02"))
	require.NoError(t, userB.SendComment(cmt1Id, "Comment on Card 2", "col02", msg2Id))

	// Wait for messages to be persisted before grouping
	var tmp harness.MessageResponse
	for range 5 {
		userA.MustWaitForEvent(t, "msg", &tmp)
	}
	userA.FlushEvents()
	userB.FlushEvents()

	group1Id := fmt.Sprintf("grp1-%d", time.Now().UnixNano())
	group2Id := fmt.Sprintf("grp2-%d", time.Now().UnixNano())

	t.Run("Non-owner cannot create group", func(t *testing.T) {
		require.NoError(t, userB.CreateGroup(group1Id, []string{msg1Id, msg2Id}, nil, "col01", 0))
		require.NoError(t, userA.MustNotReceiveEvent("grp"))
		require.NoError(t, userB.MustNotReceiveEvent("grp"))
	})

	t.Run("Validation rejects group with fewer than 2 messages or invalid category", func(t *testing.T) {
		require.NoError(t, userA.CreateGroup(group1Id, []string{msg1Id}, nil, "col01", 0))
		require.NoError(t, userA.MustNotReceiveEvent("grp"))

		require.NoError(t, userA.CreateGroup(group1Id, []string{msg1Id, msg2Id}, nil, "invalid-col", 0))
		require.NoError(t, userA.MustNotReceiveEvent("grp"))
	})

	t.Run("Owner creates group and updates message and comment categories", func(t *testing.T) {
		require.NoError(t, userA.CreateGroup(group1Id, []string{msg1Id, msg2Id}, nil, "col01", 0))

		var grpResA, grpResB harness.GroupResponse
		userA.MustWaitForEvent(t, "grp", &grpResA)
		userB.MustWaitForEvent(t, "grp", &grpResB)

		require.Equal(t, group1Id, grpResA.Id)
		require.Equal(t, "col01", grpResA.Category)
		require.Equal(t, 0, grpResA.Position)
		require.ElementsMatch(t, []string{msg1Id, msg2Id}, grpResA.MessageIds)
		require.Empty(t, grpResA.UndoGroupIds)
		require.Equal(t, grpResA.Id, grpResB.Id)

		userA.FlushEvents()
		userB.FlushEvents()

		// Re-register to verify persisted group, message category, and comment category
		require.NoError(t, userB.Register())
		var regRes harness.RegisterResponse
		userB.MustWaitForEvent(t, "reg", &regRes)

		require.Len(t, regRes.Groups, 1)
		require.Equal(t, group1Id, regRes.Groups[0].Id)
		require.ElementsMatch(t, []string{msg1Id, msg2Id}, regRes.Groups[0].MessageIds)

		for _, m := range regRes.Messages {
			if m.Id == msg2Id {
				require.Equal(t, "col01", m.Category)
			}
		}
		for _, c := range regRes.Comments {
			if c.Id == cmt1Id {
				require.Equal(t, "col01", c.Category)
			}
		}

		userA.FlushEvents()
		userB.FlushEvents()
	})

	t.Run("Owner can pin and unpin a group", func(t *testing.T) {
		// Non-owner cannot pin group
		require.NoError(t, userB.PinGroup(group1Id, true))
		require.NoError(t, userA.MustNotReceiveEvent("pin"))
		require.NoError(t, userB.MustNotReceiveEvent("pin"))

		// Owner pins group
		require.NoError(t, userA.PinGroup(group1Id, true))
		var pinResA, pinResB harness.PinResponse
		userA.MustWaitForEvent(t, "pin", &pinResA)
		userB.MustWaitForEvent(t, "pin", &pinResB)

		require.Equal(t, group1Id, pinResA.Id)
		require.True(t, pinResA.Pin)
		require.Equal(t, group1Id, pinResB.Id)
		require.True(t, pinResB.Pin)

		// Verify GroupPins in registration response
		require.NoError(t, userB.Register())
		var regRes harness.RegisterResponse
		userB.MustWaitForEvent(t, "reg", &regRes)
		require.Contains(t, regRes.GroupPins, group1Id)
		require.NotContains(t, regRes.Pins, group1Id)

		userA.FlushEvents()
		userB.FlushEvents()
	})

	t.Run("Owner can merge groups and cleans up undone-group pin", func(t *testing.T) {
		// Create second group and pin it
		require.NoError(t, userA.CreateGroup(group2Id, []string{msg3Id, msg4Id}, nil, "col01", 1))
		var grpRes harness.GroupResponse
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		require.NoError(t, userA.PinGroup(group2Id, true))
		var pinRes harness.PinResponse
		userA.MustWaitForEvent(t, "pin", &pinRes)
		userB.MustWaitForEvent(t, "pin", &pinRes)

		userA.FlushEvents()
		userB.FlushEvents()

		// Merge group2 into group1
		require.NoError(t, userA.MergeGroup(group1Id, nil, []string{group2Id}))
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		require.Equal(t, group1Id, grpRes.Id)
		require.ElementsMatch(t, []string{msg1Id, msg2Id, msg3Id, msg4Id}, grpRes.MessageIds)
		require.Equal(t, []string{group2Id}, grpRes.UndoGroupIds)

		// Re-register to verify group2 and its pin were removed
		require.NoError(t, userB.Register())
		var regRes harness.RegisterResponse
		userB.MustWaitForEvent(t, "reg", &regRes)
		require.Len(t, regRes.Groups, 1)
		require.Equal(t, group1Id, regRes.Groups[0].Id)
		require.NotContains(t, regRes.GroupPins, group2Id)
		require.Contains(t, regRes.GroupPins, group1Id)

		userA.FlushEvents()
		userB.FlushEvents()
	})

	t.Run("Owner can change group category and updates messages and comments", func(t *testing.T) {
		// Non-owner cannot change group category
		require.NoError(t, userB.ChangeGroupCategory(group1Id, "col03"))
		require.NoError(t, userA.MustNotReceiveEvent("grp"))

		// Owner changes group category to col03
		require.NoError(t, userA.ChangeGroupCategory(group1Id, "col03"))
		var grpRes harness.GroupResponse
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		require.Equal(t, group1Id, grpRes.Id)
		require.Equal(t, "col03", grpRes.Category)
		require.ElementsMatch(t, []string{msg1Id, msg2Id, msg3Id, msg4Id}, grpRes.MessageIds)

		// Verify persisted categories on messages and comments
		require.NoError(t, userB.Register())
		var regRes harness.RegisterResponse
		userB.MustWaitForEvent(t, "reg", &regRes)
		for _, m := range regRes.Messages {
			if m.Id == msg1Id || m.Id == msg2Id || m.Id == msg3Id || m.Id == msg4Id {
				require.Equal(t, "col03", m.Category)
			}
		}
		for _, c := range regRes.Comments {
			if c.Id == cmt1Id {
				require.Equal(t, "col03", c.Category)
			}
		}

		userA.FlushEvents()
		userB.FlushEvents()
	})

	t.Run("Owner can pop message from group", func(t *testing.T) {
		// Non-owner cannot pop message from group
		require.NoError(t, userB.PopGroup(group1Id, msg4Id))
		require.NoError(t, userA.MustNotReceiveEvent("grp"))

		require.NoError(t, userA.PopGroup(group1Id, msg4Id))
		var grpRes harness.GroupResponse
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		require.Equal(t, group1Id, grpRes.Id)
		require.ElementsMatch(t, []string{msg1Id, msg2Id, msg3Id}, grpRes.MessageIds)
		require.Empty(t, grpRes.UndoGroupIds)

		userA.FlushEvents()
		userB.FlushEvents()
	})

	t.Run("Owner can ungroup and cleans up group pin", func(t *testing.T) {
		// Non-owner cannot ungroup
		require.NoError(t, userB.Ungroup(group1Id))
		require.NoError(t, userA.MustNotReceiveEvent("grp"))

		// Owner ungroups
		require.NoError(t, userA.Ungroup(group1Id))
		var grpRes harness.GroupResponse
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		require.Equal(t, group1Id, grpRes.Id)
		require.Empty(t, grpRes.MessageIds)
		require.Equal(t, []string{group1Id}, grpRes.UndoGroupIds)

		// Verify group and its pin are removed, while messages remain
		require.NoError(t, userB.Register())
		var regRes harness.RegisterResponse
		userB.MustWaitForEvent(t, "reg", &regRes)
		require.Empty(t, regRes.Groups)
		require.NotContains(t, regRes.GroupPins, group1Id)
		require.GreaterOrEqual(t, len(regRes.Messages), 4)

		userA.FlushEvents()
		userB.FlushEvents()
	})

	t.Run("Deleting a message in a 2-message group dissolves the group", func(t *testing.T) {
		group3Id := fmt.Sprintf("grp3-%d", time.Now().UnixNano())
		require.NoError(t, userA.CreateGroup(group3Id, []string{msg3Id, msg4Id}, nil, "col01", 0))
		var grpRes harness.GroupResponse
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		userA.FlushEvents()
		userB.FlushEvents()

		// Delete msg3
		require.NoError(t, userA.DeleteGroupedMessage(msg3Id, group3Id))
		var delRes harness.DeleteMessageResponse
		userA.MustWaitForEvent(t, "del", &delRes)
		userB.MustWaitForEvent(t, "del", &delRes)

		require.Equal(t, msg3Id, delRes.Id)
		require.Equal(t, []string{group3Id}, delRes.UndoGroupIds)

		require.NoError(t, userB.Register())
		var regRes harness.RegisterResponse
		userB.MustWaitForEvent(t, "reg", &regRes)
		require.Empty(t, regRes.Groups)

		userA.FlushEvents()
		userB.FlushEvents()
	})

	t.Run("Popping-out a message in a 2-message group dissolves the group", func(t *testing.T) {
		group3Id := fmt.Sprintf("grp3-%d", time.Now().UnixNano())
		require.NoError(t, userA.CreateGroup(group3Id, []string{msg4Id, msg5Id}, nil, "col01", 0))
		var grpRes harness.GroupResponse
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		userA.FlushEvents()
		userB.FlushEvents()

		// Pop msg4
		require.NoError(t, userA.PopGroup(group3Id, msg4Id))
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		require.Equal(t, group3Id, grpRes.Id)
		require.Empty(t, grpRes.MessageIds)
		require.Equal(t, []string{group3Id}, grpRes.UndoGroupIds)

		userA.FlushEvents()
		userB.FlushEvents()
	})

	t.Run("Creating new group by Selecting Group1, Group2, Message6 should dissolve Group1 and Group2", func(t *testing.T) {
		group4Id := fmt.Sprintf("grp4-%d", time.Now().UnixNano())

		require.NoError(t, userA.CreateGroup(group1Id, []string{msg1Id, msg2Id}, nil, "col01", 0))
		require.NoError(t, userA.CreateGroup(group2Id, []string{msg4Id, msg5Id}, nil, "col02", 0))

		userA.FlushEvents()
		userB.FlushEvents()

		// Create
		require.NoError(t, userA.CreateGroup(group4Id, []string{msg6Id, msg1Id, msg2Id, msg4Id, msg5Id}, []string{group1Id, group2Id}, "col02", 0))

		var grpRes harness.GroupResponse
		userA.MustWaitForEvent(t, "grp", &grpRes)

		require.Equal(t, group4Id, grpRes.Id)
		require.ElementsMatch(t, []string{msg6Id, msg1Id, msg2Id, msg4Id, msg5Id}, grpRes.MessageIds)
		require.ElementsMatch(t, []string{group1Id, group2Id}, grpRes.UndoGroupIds)

		// Cleanup
		require.NoError(t, userA.Ungroup(group4Id))

		userA.FlushEvents()
		userB.FlushEvents()
	})

	t.Run("Delete group deletes group, members, comments, and pins", func(t *testing.T) {
		deleteGroupId := fmt.Sprintf("grp-del-%d", time.Now().UnixNano())

		require.NoError(t, userA.CreateGroup(deleteGroupId, []string{msg1Id, msg2Id}, nil, "col01", 0))
		var grpRes harness.GroupResponse
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		// Add a comment on one of the grouped messages and pin the group
		cmtId := fmt.Sprintf("cmt-del-%d", time.Now().UnixNano())
		require.NoError(t, userB.SendComment(cmtId, "Comment inside group", "col01", msg1Id))
		var cmtRes harness.MessageResponse
		userA.MustWaitForEvent(t, "msg", &cmtRes)
		userB.MustWaitForEvent(t, "msg", &cmtRes)

		require.NoError(t, userA.PinMessage(msg1Id, true))
		var pinRes harness.PinResponse
		userA.MustWaitForEvent(t, "pin", &pinRes)
		userB.MustWaitForEvent(t, "pin", &pinRes)
		require.NoError(t, userA.PinGroup(deleteGroupId, true))
		userA.MustWaitForEvent(t, "pin", &pinRes)
		userB.MustWaitForEvent(t, "pin", &pinRes)

		// Non-owner cannot delete group
		require.NoError(t, userB.DeleteGroup(deleteGroupId))
		require.NoError(t, userA.MustNotReceiveEvent("grp"))

		// Owner deletes group
		require.NoError(t, userA.DeleteGroup(deleteGroupId))
		userA.MustWaitForEvent(t, "grp", &grpRes)
		userB.MustWaitForEvent(t, "grp", &grpRes)

		require.Equal(t, harness.GroupCmdDelete, grpRes.Cmd)
		require.Equal(t, deleteGroupId, grpRes.Id)
		require.ElementsMatch(t, []string{msg1Id, msg2Id}, grpRes.MessageIds)
		require.Equal(t, []string{deleteGroupId}, grpRes.UndoGroupIds)

		// Verify group, member messages, comment, and group pin are all removed
		require.NoError(t, userB.Register())
		var regRes harness.RegisterResponse
		userB.MustWaitForEvent(t, "reg", &regRes)
		require.NotContains(t, regRes.GroupPins, deleteGroupId)
		require.NotContains(t, regRes.Pins, msg1Id)
		for _, g := range regRes.Groups {
			require.NotEqual(t, deleteGroupId, g.Id)
		}
		for _, m := range regRes.Messages {
			require.NotEqual(t, msg1Id, m.Id)
			require.NotEqual(t, msg2Id, m.Id)
		}
		for _, c := range regRes.Comments {
			require.NotEqual(t, cmtId, c.Id)
		}
	})

	t.Run("Locking board blocks group actions", func(t *testing.T) {
		require.NoError(t, userA.LockBoard(true))
		userA.FlushEvents()
		userB.FlushEvents()

		lockedGroupId := fmt.Sprintf("grp-locked-%d", time.Now().UnixNano())
		require.NoError(t, userA.CreateGroup(lockedGroupId, []string{msg1Id, msg4Id}, nil, "col01", 0))
		require.NoError(t, userA.MustNotReceiveEvent("grp"))
		require.NoError(t, userB.MustNotReceiveEvent("grp"))
	})
}
