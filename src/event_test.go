package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"testing"
)

// go test ./... -v
// go test -race ./...

// --------------------
// Test helpers / mocks
// --------------------

type mockHandler struct {
	handleCalled     bool
	broadcastCalled  bool
	panicOnBroadcast bool
}

func (m *mockHandler) Handle(e *Event, h *Hub) {
	m.handleCalled = true
}

func (m *mockHandler) Broadcast(_ *Event, _ *Message, _ *Hub) {
	m.broadcastCalled = true
	if m.panicOnBroadcast {
		panic("boom")
	}
}

func marshalPayload(t *testing.T, v any) jsontext.Value {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	return jsontext.Value(b)
}

// --------------------
// GetHandler tests
// --------------------

func TestGetHandler_ValidType(t *testing.T) {
	event := &Event{
		Type: "msg",
		Payload: marshalPayload(t, MessageEvent{
			Content: "hello",
		}),
	}

	h, err := event.GetHandler()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if h == nil {
		t.Fatal("expected handler, got nil")
	}

	// Verify the returned type is a pointer to MessageEvent
	msgEvent, ok := h.(*MessageEvent)
	if !ok {
		t.Fatalf("expected *MessageEvent, got %T", h)
	}

	if msgEvent.Content != "hello" {
		t.Errorf("expected payload text 'hello', got '%s'", msgEvent.Content)
	}
}

func TestGetHandler_PinEvent(t *testing.T) {
	event := &Event{
		Type: "pin",
		Payload: marshalPayload(t, PinEvent{
			ItemId: "item123",
			Pin:    true,
		}),
	}

	h, err := event.GetHandler()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if h == nil {
		t.Fatal("expected handler, got nil")
	}

	pinEvent, ok := h.(*PinEvent)
	if !ok {
		t.Fatalf("expected *PinEvent, got %T", h)
	}

	if pinEvent.ItemId != "item123" || !pinEvent.Pin {
		t.Errorf("unexpected PinEvent values: %+v", pinEvent)
	}
}

func TestGetHandler_GroupEvent_Subcommands(t *testing.T) {
	tests := []struct {
		name       string
		event      GroupEvent
		wantCmd    GroupCommand
		wantId     string
		wantMsgId  string
		wantCat    string
		wantMsgLen int
	}{
		{
			name: "create subcommand",
			event: GroupEvent{
				Cmd:        GroupCmdCreate,
				Id:         "group-1",
				MessageIds: []string{"msg-1", "msg-2"},
				Category:   "col01",
				Position:   0,
			},
			wantCmd:    GroupCmdCreate,
			wantId:     "group-1",
			wantCat:    "col01",
			wantMsgLen: 2,
		},
		{
			name: "merge subcommand",
			event: GroupEvent{
				Cmd:        GroupCmdMerge,
				Id:         "group-1",
				MessageIds: []string{"msg-1", "msg-2", "msg-3"},
				GroupIds:   []string{"group-2"},
			},
			wantCmd:    GroupCmdMerge,
			wantId:     "group-1",
			wantMsgLen: 3,
		},
		{
			name: "ungroup subcommand",
			event: GroupEvent{
				Cmd: GroupCmdUngroup,
				Id:  "group-1",
			},
			wantCmd: GroupCmdUngroup,
			wantId:  "group-1",
		},
		{
			name: "pop subcommand",
			event: GroupEvent{
				Cmd:       GroupCmdPop,
				Id:        "group-1",
				MessageId: "msg-2",
			},
			wantCmd:   GroupCmdPop,
			wantId:    "group-1",
			wantMsgId: "msg-2",
		},
		{
			name: "catchange subcommand",
			event: GroupEvent{
				Cmd:      GroupCmdCatChange,
				Id:       "group-1",
				Category: "col02",
			},
			wantCmd: GroupCmdCatChange,
			wantId:  "group-1",
			wantCat: "col02",
		},
		{
			name: "delete subcommand",
			event: GroupEvent{
				Cmd: GroupCmdDelete,
				Id:  "group-1",
			},
			wantCmd: GroupCmdDelete,
			wantId:  "group-1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			event := &Event{
				Type:    "grp",
				Payload: marshalPayload(t, tc.event),
			}

			h, err := event.GetHandler()
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if h == nil {
				t.Fatal("expected handler, got nil")
			}

			grpEvent, ok := h.(*GroupEvent)
			if !ok {
				t.Fatalf("expected *GroupEvent, got %T", h)
			}

			if grpEvent.Cmd != tc.wantCmd {
				t.Errorf("expected cmd %q, got %q", tc.wantCmd, grpEvent.Cmd)
			}
			if grpEvent.Id != tc.wantId {
				t.Errorf("expected id %q, got %q", tc.wantId, grpEvent.Id)
			}
			if tc.wantMsgId != "" && grpEvent.MessageId != tc.wantMsgId {
				t.Errorf("expected msgId %q, got %q", tc.wantMsgId, grpEvent.MessageId)
			}
			if tc.wantCat != "" && grpEvent.Category != tc.wantCat {
				t.Errorf("expected cat %q, got %q", tc.wantCat, grpEvent.Category)
			}
			if tc.wantMsgLen > 0 && len(grpEvent.MessageIds) != tc.wantMsgLen {
				t.Errorf("expected %d messageIds, got %d", tc.wantMsgLen, len(grpEvent.MessageIds))
			}
		})
	}
}

func TestGetHandler_UnknownType(t *testing.T) {
	event := &Event{
		Type:    "unknown",
		Payload: jsontext.Value(`{}`),
	}

	h, err := event.GetHandler()
	if err == nil {
		t.Fatal("expected error for unknown event type, got nil")
	}
	if h != nil {
		t.Fatal("expected nil, but got a handler for unknown event type")
	}
}

func TestGetHandler_InvalidJSON(t *testing.T) {
	event := &Event{
		Type:    "msg",
		Payload: jsontext.Value(`{"content": "missing_quote}`), // Invalid JSON
	}

	h, err := event.GetHandler()
	if err == nil {
		t.Fatal("error for malformed JSON payload, got nil")
	}
	if h != nil {
		t.Fatal("expected nil, but got a handler")
	}
}

// --------------------
// Handle() tests
// --------------------

func TestEvent_Handle_CallsHandler(t *testing.T) {
	mock := &mockHandler{}

	registry["test"] = func(_ jsontext.Value) (EventHandler, error) {
		return mock, nil
	}
	t.Cleanup(func() { delete(registry, "test") })

	event := &Event{
		Type:    "test",
		Payload: jsontext.Value(`{}`),
	}

	event.Handle(nil)

	if !mock.handleCalled {
		t.Fatal("expected Handle to be called")
	}
}

func TestEvent_Handle_UnknownType_DoesNotPanic(t *testing.T) {
	event := &Event{
		Type:    "nope",
		Payload: jsontext.Value(`{}`),
	}

	// Should not panic
	event.Handle(nil)
}

// func TestHandle_Safety(t *testing.T) {
// 	// Test that Handle handles errors gracefully (no type assertions to fail)
// 	e := &Event{
// 		Type:    "invalid",
// 		Payload: nil,
// 	}

// 	// Should not crash, just log an error internally via slog
// 	e.Handle(&Hub{})
// }

// --------------------
// Broadcast() tests
// --------------------

func TestEvent_Broadcast_CallsHandler(t *testing.T) {
	mock := &mockHandler{}

	registry["test"] = func(_ jsontext.Value) (EventHandler, error) {
		return mock, nil
	}
	t.Cleanup(func() { delete(registry, "test") })

	event := &Event{
		Type:    "test",
		Payload: jsontext.Value(`{}`),
	}

	event.Broadcast(nil, nil)

	if !mock.broadcastCalled {
		t.Fatal("expected Broadcast to be called")
	}
}

func TestEvent_Broadcast_RecoversFromPanic(t *testing.T) {
	mock := &mockHandler{panicOnBroadcast: true}

	registry["test"] = func(_ jsontext.Value) (EventHandler, error) {
		return mock, nil
	}
	t.Cleanup(func() { delete(registry, "test") })

	event := &Event{
		Type:    "test",
		Payload: jsontext.Value(`{}`),
	}

	// Should not panic
	event.Broadcast(nil, nil)

	if !mock.broadcastCalled {
		t.Fatal("expected Broadcast to be called even with panic")
	}
}

// // PanicEvent is used specifically to test the recovery logic
// type PanicEvent struct{}

// func (p *PanicEvent) Handle(e *Event, h *Hub)      { panic("simulated crash") }
// func (p *PanicEvent) Broadcast(m *Message, h *Hub) { panic("simulated crash") }
// func TestBroadcast_PanicRecovery(t *testing.T) {
// 	// Temporarily register a panicking event for testing
// 	registry["panic"] = makeFactory[PanicEvent]()

// 	e := &Event{
// 		Type:    "panic",
// 		Payload: json.RawMessage(`{}`),
// 	}

// 	// Execute Broadcast.
// 	// If the recovery logic fails, the test runner itself will crash.
// 	// If it succeeds, the code will log the error and return normally.
// 	defer func() {
// 		if r := recover(); r != nil {
// 			t.Errorf("Test panicked! The recover() in Broadcast failed to catch: %v", r)
// 		}
// 	}()

// 	// Passing nil for Hub/Message as they aren't needed for the panic check
// 	e.Broadcast(nil, nil)

// 	// If we reached here, the panic was caught successfully.
// }

// --------------------
// Factory behavior test
// --------------------

func TestFactory_ReturnsNewInstanceEachTime(t *testing.T) {
	event1 := &Event{
		Type: "msg",
		Payload: marshalPayload(t, MessageEvent{
			Content: "one",
		}),
	}

	event2 := &Event{
		Type: "msg",
		Payload: marshalPayload(t, MessageEvent{
			Content: "two",
		}),
	}

	h1, err1 := event1.GetHandler()
	h2, err2 := event2.GetHandler()

	if err1 != nil || err2 != nil {
		t.Fatalf("unexpected errors: %v %v", err1, err2)
	}

	if h1 == h2 {
		t.Fatal("expected distinct handler instances")
	}
}
