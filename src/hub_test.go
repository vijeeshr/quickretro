// hub_test.go
package main

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestBroadcastRemovesBackpressuredClientWithoutBlockingHub(t *testing.T) {
	hub := &Hub{
		clients: make(map[string]map[*Client]bool),
	}

	slowClient := &Client{
		id:    "user",
		group: "board",
		hub:   hub,
		send:  make(chan any, 1),
	}

	activeClient := &Client{
		id:    "user",
		group: "board",
		hub:   hub,
		send:  make(chan any, 1),
	}

	hub.clients["board"] = map[*Client]bool{
		slowClient:   true,
		activeClient: true,
	}

	// Fill the slow client's send buffer.
	slowClient.send <- "queued"

	done := make(chan struct{})

	go func() {
		(&PinEvent{
			ItemId: "message",
			Pin:    true,
		}).Broadcast(&Event{Group: "board"}, nil, hub)

		close(done)
	}()

	// The broadcast must complete without blocking on client removal.
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("broadcast blocked while removing a backpressured client")
	}

	// The backpressured client should have been removed.
	if _, found := hub.clients["board"][slowClient]; found {
		t.Fatal("backpressured client was not removed")
	}

	// The active client should remain registered.
	if _, found := hub.clients["board"][activeClient]; !found {
		t.Fatal("active client was unexpectedly removed")
	}

	// The active client should have received the broadcast.
	select {
	case <-activeClient.send:
		// Expected.
	default:
		t.Fatal("active client did not receive broadcast")
	}

	// The slow client's existing queued message should remain readable.
	if got := <-slowClient.send; got != "queued" {
		t.Fatalf("unexpected queued message: got %v, want %q", got, "queued")
	}

	// Its send channel should have been closed during removal.
	if _, open := <-slowClient.send; open {
		t.Fatal("backpressured client's send channel was not closed")
	}
}

func TestHubRunContinuesAfterBackpressuredClientRemoval(t *testing.T) {
	ctx := context.Background()
	server, err := miniredis.Run()
	if err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	t.Cleanup(server.Close)

	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	connector := &RedisConnector{
		ctx:        ctx,
		client:     client,
		subscriber: client.Subscribe(ctx),
		timeToLive: time.Hour,
	}
	t.Cleanup(connector.Close)

	const board = "board"
	if err := connector.subscriber.Subscribe(ctx, board); err != nil {
		t.Fatalf("subscribe to board: %v", err)
	}
	message, err := connector.subscriber.Receive(ctx)
	if err != nil {
		t.Fatalf("receive subscription acknowledgement: %v", err)
	}
	subscription, ok := message.(*redis.Subscription)
	if !ok || subscription.Kind != "subscribe" || subscription.Channel != board {
		t.Fatalf("unexpected subscription acknowledgement: %#v", message)
	}

	hub := newHub(connector)
	go hub.run()
	t.Cleanup(func() {
		hub.shutdown()
		select {
		case <-hub.done:
		case <-time.After(2 * time.Second):
			t.Error("hub did not stop")
		}
	})

	slowClient := &Client{id: "user", group: board, hub: hub, send: make(chan any, 1)}
	activeClient := &Client{id: "user", group: board, hub: hub, send: make(chan any, 1)}
	hub.register <- slowClient
	hub.register <- activeClient

	// Fill one client queue so the first broadcast must remove it.
	slowClient.send <- "queued"
	connector.Publish(board, &BroadcastArgs{Event: &Event{
		Type:    "pin",
		Group:   board,
		Payload: marshalPayload(t, PinEvent{ItemId: "message", Pin: true}),
	}})

	select {
	case message := <-activeClient.send:
		response, ok := message.(*PinResponse)
		if !ok || !response.Pin {
			t.Fatalf("unexpected first broadcast: %#v", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("hub did not process the broadcast that removes the backpressured client")
	}

	// A closed channel is observable proof that the hub removed the slow client.
	if got := <-slowClient.send; got != "queued" {
		t.Fatalf("unexpected queued message: got %v, want %q", got, "queued")
	}
	if _, open := <-slowClient.send; open {
		t.Fatal("backpressured client's send channel was not closed")
	}

	// A second Pub/Sub event proves hub.run is still receiving events after that removal.
	connector.Publish(board, &BroadcastArgs{Event: &Event{
		Type:    "pin",
		Group:   board,
		Payload: marshalPayload(t, PinEvent{ItemId: "message", Pin: false}),
	}})

	select {
	case message := <-activeClient.send:
		response, ok := message.(*PinResponse)
		if !ok || response.Pin {
			t.Fatalf("unexpected subsequent broadcast: %#v", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("hub stopped processing Pub/Sub events after removing a backpressured client")
	}
}
