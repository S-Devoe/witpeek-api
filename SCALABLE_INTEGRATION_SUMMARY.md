# Scalable WebSocket Integration Summary

This document shows how scalable WebSockets are integrated in this codebase and how to extend it to multi-node. It mirrors the code in `internal/websocket/`.

Code map:

- Router wiring: `internal/router/router.go`
- Core hub: `internal/websocket/hub.go`
- Client pumps: `internal/websocket/client.go`
- Server + DB: `internal/websocket/handler.go`
- Pub/Sub: `internal/websocket/redis.go`, `internal/websocket/distributed.go`
- Sharded hub (optional): `internal/websocket/scalable_hub.go`, `internal/websocket/scalable_example.go`
- Message model: `internal/websocket/message.go`

## 1) How it’s wired

```mermaid
flowchart LR
  APP[Fiber App] -->|app.Get("/ws", wsServer.HandleWebSocket())| WS[WSServer]
  WS --> HUB[Hub]
  WS --> DB[(PostgreSQL)]
  WS -. optional .-> REDIS[(Redis)]
```

In `router.go`:

- Create Hub: `hub := ws.NewHub(); go hub.Run()`
- Create WSServer: `wsServer := ws.NewWSServer(hub, deps)` and `hub.SetWSServer(wsServer)`
- Enable Redis subscriber if present: `if deps.RedisClient != nil { go ws.StartRedisSubscriber(hub, deps.RedisClient) }`
- Expose `/ws` with upgrade middleware and `wsServer.HandleWebSocket()`

## 2) Authentication

- Clients connect to `/ws?token=<JWT>`.
- `WSServer.HandleWebSocket` verifies the JWT using `Deps.TokenMaker`.
- Parsed user ULID is attached to the new `Client` and registered with `Hub`.

## 3) Client lifecycle

- On connect: user marked online; undelivered messages pulled from DB and pushed to client.
- readPump: parses JSON event envelope `{ event, data }`, builds a `Message`, and dispatches to `Hub.HandleMessage`.
- writePump: wraps server `Message` into `{ event, data }` and writes; sends ping frames periodically.

Limits and timeouts (from `client.go`):

- 8 KB max message size; 36s ping; 60s pong wait; 30s write timeout.

## 4) Message flow and persistence

Text/file messages (personal):

- `Hub.handlePersonalMessage` delegates to `WSServer.SendPersonalMessage` / `SendPersonalFileMessage`.
- These functions: generate ULID → determine/create chat → save to DB → decide delivery state:
  - recipient online? if yes, check if actively viewing chat → mark read; else mark delivered.
  - offline → mark sent to enable offline retrieval.
- Always echo to sender.

Group messages:

- `Hub.handleGroupMessage` ensures membership, then `WSServer.SendGroupMessage` / `SendGroupFileMessage` saves and fans out via `Hub.SendToRoom`.

Read receipts:

- Client sends `read_receipt` with `{ chat_id, last_read_message_id }`.
- `Hub.handleReadReceipt` calls `WSServer.HandleMarkMessagesAsReadUpTo` which updates DB (often batched).

Pagination:

- `get_messages` and `get_file_messages` return `messages_result` with `messages`, `hasMore`, `nextCursor`.

Typing:

- `typing_start` / `typing_stop` handled by `WSServer.HandleTypingIndicator`.

## 5) Fanout APIs in Hub

- `SendToUser(userID, msg)` — sends to all connections for a user.
- `SendToRoom(roomID, msg)` — iterates room member IDs and calls `SendToUser`.
- `BroadcastToAll(msg)` — fanout to every connected client.

Distributed helpers in `WSServer` mirror these with Redis publish:

- `SendToUserDistributed`, `SendToRoomDistributed`, `BroadcastToAllDistributed`.

## 6) Multi-node with Redis

```mermaid
sequenceDiagram
  participant WS1 as Node A
  participant R as Redis
  participant WS2 as Node B

  WS1->>R: Publish {type:user|room|global, payload}
  R-->>WS2: Deliver via Pub/Sub
  WS2->>WS2: Local hub fanout to recipients
```

- Subscriber (`StartRedisSubscriber`) runs if `Deps.RedisClient != nil`.
- When a node publishes, others receive and deliver locally.
- Use a load balancer (ideally sticky) above Fiber instances.

## 7) Optional sharded hub

- `scalable_hub.go` provides a shard-per-bucket data structure to reduce lock contention.
- Adoption path:
  - Replace `NewHub()` usage with a sharded variant; keep `WSServer` the same.
  - Migrate `SendToUser/Room` to their optimized equivalents.

Example sizing:

```go
shardCount := 32 // ~10k conns
workerCount := 8 // ≈ CPU cores
```

## 8) Operations and metrics

Track:

- Online users (`GetOnlineUserCount`), total connections (`GetTotalConnectionCount`).
- Message rates and latencies (app metrics/logs).
- DB query times in send/read-receipt paths.
- Redis pub/sub latency (if enabled).
- Memory via `runtime.MemStats`.

## 9) Security and limits

- Only authenticated clients (JWT in query param).
- Enforce 8KB max payload, ping/pong deadlines.
- Validate and sanitize before DB writes.

## 10) Quick reference

- Connect: `wss://<host>/ws?token=<JWT>`
- Envelope: `{ event, data }`
- Events: chat_message, file_message, typing_start/stop, read_receipt, chat_focus/chat_blur, get_messages, get_file_messages, messages_result, error
- Default page size: 25
