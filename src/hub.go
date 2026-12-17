package main

import (
	json "encoding/json/v2"
	"log/slog"
	"sync"
)

type Hub struct {
	clients    map[string]map[*Client]bool // Board-wise clients. Board is like a typical "room".
	register   chan *Client
	unregister chan *Client
	redis      *RedisConnector
	stop       chan struct{}
	done       chan struct{}
	stopOnce   sync.Once
}

func newHub(r *RedisConnector) *Hub {
	return &Hub{
		clients:    make(map[string]map[*Client]bool),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		redis:      r,
		stop:       make(chan struct{}),
		done:       make(chan struct{}),
	}
}

func (hub *Hub) run() {
	defer close(hub.done)

	broadcasts := hub.redis.subscriber.Channel()
	for {
		select {
		case <-hub.stop:
			// // Graceful shutdown?
			// for _, clients := range hub.clients {
			// 	for client := range clients {
			// 		delete(clients, client)
			// 		close(client.send)
			// 	}
			// }
			return
		case client := <-hub.register:
			// Create group/board/room if it doesn't exist
			if _, ok := hub.clients[client.group]; !ok {
				hub.clients[client.group] = make(map[*Client]bool)
			}
			hub.clients[client.group][client] = true // Insert or Update
			// hub.clients[client] = true
		case client := <-hub.unregister:
			hub.unregisterClient(client)
		case broadcast, ok := <-broadcasts:
			if !ok {
				return
			}
			if broadcast == nil {
				continue
			}

			var args BroadcastArgs
			if err := json.Unmarshal([]byte(broadcast.Payload), &args); err != nil {
				slog.Error("Error unmarshalling to BroadcastArgs from redis channel in hub", "details", err.Error(), "payload", broadcast.Payload)
				continue
			}
			if args.Event == nil {
				slog.Error("Missing event in Redis broadcast", "payload", broadcast.Payload)
				continue
			}
			args.Event.Broadcast(args.Message, hub)
		}
	}
}

// shutdown stops the hub loop. It is used during shutdown and tests.
func (hub *Hub) shutdown() {
	hub.stopOnce.Do(func() { close(hub.stop) })
}

// unregisterClient removes a client while the hub owns its registry. Broadcast
// handlers call this directly when a client's outbound queue is full: sending to
// hub.unregister there would block because the hub is already busy broadcasting.
// NOTE:
// - Ensure this method is only called from the Hub goroutine because hub.clients is not concurrency-safe.
// - Direct unregistration is only safe from the Hub's event loop.
// - Calls to this method from Broadcast implementations make them coupled to Hub's internal lifecycle management.
func (hub *Hub) unregisterClient(client *Client) {
	if connections, ok := hub.clients[client.group]; ok {
		if _, exists := connections[client]; exists {
			// Remove the client and close their channel
			delete(connections, client)
			close(client.send)

			// Broadcast departure
			// Check if this user still has another active connection on this board
			// Mostly happens when the same board is opened in multiple browser tabs
			hasOtherActive := false
			for activeClient := range connections {
				if activeClient.id == client.id {
					hasOtherActive = true
					break
				}
			}

			// Broadcast departure, and only if it was the last connection
			if !hasOtherActive {
				// We do this here so it's guaranteed to fire exactly once per disconnect
				hub.broadcastUserLeft(client)
			} else {
				slog.Debug("User closed a tab but still has other active connection(s)", "user", client.id, "board", client.group)
			}

			// Cleanup group if empty
			// len(connections) works here because connections points to the same underlying memory as the map(a reference type) stored in the hub.clients registry
			// delete(connections, client) modified the actual map. Because connections and hub.clients[client.group] point to the same thing, the change is "live."
			if len(connections) == 0 {
				delete(hub.clients, client.group)
				hub.redis.Unsubscribe(client.group)
				slog.Info("Board empty. Unsubscribed from Redis.", "group", client.group)
			}
		}
	}
}

func (hub *Hub) sendToClient(client *Client, response any) {
	select {
	case client.send <- response:
	default:
		hub.unregisterClient(client)
	}
}

func (hub *Hub) broadcastUserLeft(c *Client) {
	userClosingEvent := &UserClosingEvent{
		By:    c.id,
		Group: c.group,
		Xid:   c.xid,
	}
	// We call Handle(nil, ...) because usually Handle(c, ...)
	// is for events coming FROM a specific client.
	// Here, the client is already gone.
	userClosingEvent.Handle(nil, hub)
}
