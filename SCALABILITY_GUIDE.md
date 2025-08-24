# WebSocket Scalability Guide

This guide explains how the Witpeek WebSocket stack scales from a single node to multi-node deployments. It is based on the actual code under `internal/websocket/` and uses diagrams to make the concepts clear.

- Code refs
  - Hub: `internal/websocket/hub.go`
  - Client pumps: `internal/websocket/client.go`
  - Server + DB integration: `internal/websocket/handler.go`
  - Redis pub/sub (optional): `internal/websocket/redis.go`, `internal/websocket/distributed.go`
  - Advanced sharded hub (optional): `internal/websocket/scalable_hub.go`, `internal/websocket/scalable_example.go`, `internal/websocket/examples.go`
  - Message schema: `internal/websocket/message.go`

## High-level architecture

```mermaid
flowchart LR
  subgraph Browser/Apps
    C1[WebSocket Client]
  end

  C1 == wss://.../ws?token=JWT ==> LB[Load Balancer]
  LB ==> A1[API Instance (Fiber)]
  A1 --> WS[WSServer]
  WS --> HUB[Hub]
  HUB <---> MAPS[(In-memory
  connections/maps)]
  WS --> DB[(PostgreSQL)]
  WS -. optional .-> REDIS[(Redis Pub/Sub)]

  classDef dim fill:#f6f8fa,stroke:#c9d1d9,color:#111
  classDef svc fill:#e6fffa,stroke:#06b6d4,color:#111
  classDef store fill:#fef9c3,stroke:#f59e0b,color:#111
  class A1,WS,HUB,LB svc
  class DB,REDIS,MAPS store
```

- WSServer handles auth, DB, and message orchestration.
- Hub manages connections and delivery fanout on a single instance.
- Redis (optional) fans out to other nodes.

## Message model and events

- Event envelope on the wire: `{ "event": string, "data": object }`
- Server responses follow the same envelope.
- Types: see `internal/websocket/message.go`
  - chat_message, file_message, typing_start, typing_stop, read_receipt, chat_focus, chat_blur, get_messages, get_file_messages, messages_result, error.

Example personal text message (client → server):

```json
{
  "event": "chat_message",
  "data": { "chatType": "personal", "to": "<ULID>", "content": "Hello" }
}
```

Example history request (client → server):

```json
{
  "event": "get_messages",
  "data": { "chatId": "<chat_id>", "cursor": "<ULID>", "limit": 25 }
}
```

Example history response (server → client):

```json
{
  "event": "messages_result",
  "data": {
    "messages": [
      /* ... */
    ],
    "hasMore": true,
    "nextCursor": "<ULID>"
  }
}
```

Read receipt (client → server):

```json
{
  "event": "read_receipt",
  "data": { "chat_id": "<chat_id>", "last_read_message_id": "<ULID>" }
}
```

## Connection lifecycle (single instance)

```mermaid
sequenceDiagram
  autonumber
  participant Cl as Client
  participant WS as WSServer
  participant Hub as Hub
  participant DB as PostgreSQL

  Cl->>WS: GET /ws?token=JWT (WebSocket upgrade)
  WS->>WS: Verify JWT (query param)
  WS->>Hub: Register client
  Note over WS: Deliver undelivered DB messages
  WS->>DB: Fetch undelivered for user
  DB-->>WS: Undelivered messages
  WS->>Hub: Send to user (confirmation + undelivered)
  Hub-->>Cl: event-wrapped messages
  rect rgba(200,200,200,0.15)
  loop Keepalive
    WS-->>Cl: ping
    Cl-->>WS: pong
  end
  end
```

Key limits (from `client.go`):

- maxMessageSize = 8 KB
- ping/pong: server pings every ~36s, expects pong within 60s
- writeWait = 30s; pongWait = 60s

## Message delivery decisions

```mermaid
flowchart TD
  A[Incoming client message] --> B{Type}
  B -->|chat_message| C{personal or group}
  C -->|personal| D[save message → DB]
  C -->|group| E[save message → DB]
  D --> F{recipient online?}
  F -->|yes| G{actively viewing chat?}
  G -->|yes| R[mark read]
  G -->|no| S[mark delivered]
  F -->|no| T[mark sent (offline)]
  D & E --> U[Hub fanout
  (SendToUser/Room)]
  U --> V[Optionally publish via Redis]
```

Where this lives in code:

- Persistence + decisions: `handler.go` (e.g., SendPersonalMessage, SendGroupMessage, markMessageAsDelivered/Read/Sent)
- Fanout: `hub.go` (SendToUser, SendToRoom, BroadcastToAll)

## Pagination and typing

- History: `get_messages` → `messages_result` with cursor-based pagination (ULID).
- File history: `get_file_messages` variant.
- Typing: `typing_start` and `typing_stop` handled by `HandleTypingIndicator`.

## Read receipts

- Client sends `read_receipt` with `chat_id` and `last_read_message_id`.
- Server marks messages up to the provided ULID as read for the user (`HandleMarkMessagesAsReadUpTo`).
- Batched processor groups updates to reduce DB load.

## Scaling across instances (distributed)

```mermaid
sequenceDiagram
  participant C as Client
  participant WS1 as Node A (WSServer+Hub)
  participant R as Redis
  participant WS2 as Node B (WSServer+Hub)

  WS1->>R: Publish broadcast {user|room|global}
  R-->>WS2: Pub/Sub message
  WS2->>WS2: Local Hub fanout to recipients
  Note over WS1,WS2: Ensures delivery across nodes
```

- Router wiring: if `Deps.RedisClient` is present, `StartRedisSubscriber` runs and distributes messages received from other nodes to the local Hub.
- Local delivery still uses Hub maps; remote delivery achieved via Redis pub/sub payloads (`distributed.go`).

## Advanced: Sharded Hub (optional)

Files: `scalable_hub.go`, `scalable_example.go`

- Provides shard-based maps to reduce lock contention under very high concurrency.
- Pattern mirrors `SendToUserOptimized`; `SendToRoomOptimized` aligns to the same style.
- Not enabled by default in `router.go` (default uses `NewHub()`). Adopt when single-node contention becomes a bottleneck.

Suggested starting values:

```go
shardCount := 32   // up to ~10k concurrent connections
workerCount := 8   // ≈ CPU cores
```

## Deployment guidance

Single instance (up to ~10k connections):

- 2 vCPU, 2–4 GB RAM
- Proper PostgreSQL pooling
- Health and metrics enabled

Multi-instance:

- Enable Redis and pub/sub subscriber
- Load balancer with sticky sessions preferred
- Shared PostgreSQL; consider read replicas for history queries

Kubernetes example (indicative):

```yaml
replicas: 3
resources:
  requests:
    cpu: "1000m"
    memory: "1Gi"
  limits:
    cpu: "4000m"
    memory: "4Gi"
```

## Observability

Track:

- Connection counts (total, per user): Hub getters in `hub.go`
- Message throughput and latency (app logs/metrics)
- DB times for save/send/read receipt paths
- Redis pub/sub latency (if enabled)
- Memory via `runtime.MemStats`

## Hardening and limits

- Enforce max 8KB per incoming message (already set).
- Authenticate via `token` query param; reject missing/invalid.
- Sanitize user inputs before DB writes.
- Apply rate limits (add middleware or WS-side counters if needed).

## Appendix: quick reference

- Connect: `wss://<host>/ws?token=<JWT>`
- Event envelope: `{ event, data }`
- Core events: chat_message, file_message, typing_start/stop, read_receipt, chat_focus/chat_blur, get_messages, get_file_messages, messages_result, error
- Default history page size: 25
