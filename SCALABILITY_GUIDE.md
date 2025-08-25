# WebSocket Scalability Guide

This guide explains how the Witpeek WebSocket stack scales from thousands to 100K+ users across single-node and multi-node deployments. The implementation uses a **HubInterface** abstraction that allows seamless switching between standard Hub and ScalableHub architectures.

## Code References

- **HubInterface**: `internal/websocket/hub_interface.go` - Unified interface for scalable architecture
- **Standard Hub**: `internal/websocket/hub.go` - Single-threaded, simple implementation
- **ScalableHub**: `internal/websocket/scalable_hub.go` - Sharded, async, high-concurrency implementation
- **Connection Manager**: `internal/websocket/connection_manager.go` - Connection limits and memory management
- **Client pumps**: `internal/websocket/client.go` - WebSocket connection handling
- **Server + DB integration**: `internal/websocket/handler.go` - Message orchestration
- **Redis pub/sub**: `internal/websocket/redis.go`, `internal/websocket/distributed.go` - Multi-node distribution
- **Message schema**: `internal/websocket/message.go` - Message types and structures

## Architecture Overview

### Single Node Architecture (Hub)

```mermaid
flowchart TB
  subgraph "Browser/Mobile Apps"
    C1[WebSocket Client 1]
    C2[WebSocket Client 2]
    C3[WebSocket Client N]
  end

  subgraph "API Server Instance"
    LB[Load Balancer]
    WS[WSServer]

    subgraph "Hub (Standard)"
      HI[HubInterface]
      H[Hub]
      CM[Connection Maps]
    end

    subgraph "Database Layer"
      DB[(PostgreSQL)]
    end
  end

  C1 -.->|wss://token=JWT| LB
  C2 -.->|wss://token=JWT| LB
  C3 -.->|wss://token=JWT| LB
  LB --> WS
  WS --> HI
  HI --> H
  H <--> CM
  WS <--> DB

  classDef client fill:#e6fffa,stroke:#06b6d4,color:#111
  classDef server fill:#fef3c7,stroke:#f59e0b,color:#111
  classDef storage fill:#dcfce7,stroke:#16a34a,color:#111

  class C1,C2,C3 client
  class LB,WS,HI,H,CM server
  class DB storage
```

### Scalable Multi-Node Architecture (ScalableHub)

```mermaid
flowchart TB
  subgraph "Load Balancer"
    LB[Nginx/HAProxy]
  end

  subgraph "Node A"
    WS1[WSServer A]
    subgraph "ScalableHub A"
      HI1[HubInterface]
      SH1[ScalableHub]
      subgraph "64 Shards"
        S1[Shard 0-15]
        S2[Shard 16-31]
        S3[Shard 32-47]
        S4[Shard 48-63]
      end
      subgraph "16 Workers"
        W1[Worker 0-3]
        W2[Worker 4-7]
        W3[Worker 8-11]
        W4[Worker 12-15]
      end
      subgraph "Async Queues"
        MQ[Message Queue<br/>20K buffer]
        RQ[Receipt Queue<br/>10K buffer]
      end
      CM1[Connection Manager<br/>100K limit, 2GB]
    end
  end

  subgraph "Node B"
    WS2[WSServer B]
    subgraph "ScalableHub B"
      HI2[HubInterface]
      SH2[ScalableHub]
      SH2_COMPONENTS[64 Shards + 16 Workers<br/>+ Async Queues + Connection Manager]
    end
  end

  subgraph "Shared Infrastructure"
    REDIS[(Redis Cluster<br/>Pub/Sub Distribution)]
    DB[(PostgreSQL<br/>Primary + Read Replicas)]
  end

  LB -.-> WS1
  LB -.-> WS2
  WS1 --> HI1
  WS2 --> HI2
  HI1 --> SH1
  HI2 --> SH2

  SH1 --> S1 & S2 & S3 & S4
  S1 & S2 & S3 & S4 --> W1 & W2 & W3 & W4
  W1 & W2 & W3 & W4 --> MQ & RQ
  SH1 --> CM1

  WS1 <--> REDIS
  WS2 <--> REDIS
  WS1 <--> DB
  WS2 <--> DB

  classDef lb fill:#e6fffa,stroke:#06b6d4,color:#111
  classDef server fill:#fef3c7,stroke:#f59e0b,color:#111
  classDef shard fill:#f3e8ff,stroke:#9333ea,color:#111
  classDef worker fill:#ecfdf5,stroke:#10b981,color:#111
  classDef queue fill:#fff7ed,stroke:#ea580c,color:#111
  classDef storage fill:#dcfce7,stroke:#16a34a,color:#111

  class LB lb
  class WS1,WS2,HI1,HI2,SH1,SH2,CM1 server
  class S1,S2,S3,S4 shard
  class W1,W2,W3,W4 worker
  class MQ,RQ queue
  class REDIS,DB storage
```

## Scaling Strategies by User Count

### Small Scale (1K-5K Users)

**Recommended**: Standard Hub with optimized connection limits

```go
// Connection limits for small scale
connectionManager := NewConnectionManager(ScaledConnectionLimits(5000))
hub := NewHub() // Standard hub implementation

// Resource requirements:
// - 1-2 vCPU, 1-2GB RAM
// - ~150-200MB memory usage
// - ~15K max connections (3 devices per user average)
```

### Medium Scale (5K-20K Users)

**Recommended**: ScalableHub with reduced shard count

```go
// Optimized for medium scale
hub := NewScalableHub(32, 8, redisClient, nodeID)
connectionManager := NewConnectionManager(ScaledConnectionLimits(20000))

// Resource requirements:
// - 2-4 vCPU, 2-4GB RAM
// - ~500MB-1GB memory usage
// - ~100K max connections
```

### Large Scale (20K-100K+ Users)

**Recommended**: Full ScalableHub with Redis clustering

```go
// Full scalable implementation
hub := NewScalableHub(64, 16, redisClient, nodeID)
connectionManager := NewConnectionManager(DefaultConnectionLimits())

// Resource requirements:
// - 4-8 vCPU, 4-8GB RAM per node
// - ~2GB memory usage per node
// - 500K max connections across nodes
```

## ScalableHub Architecture Deep Dive

### Sharding Strategy

```mermaid
flowchart TB
  subgraph "ScalableHub Sharding (64 Shards)"
    subgraph "User Distribution"
      U1[User A<br/>ULID: 01ABC...]
      U2[User B<br/>ULID: 01DEF...]
      U3[User C<br/>ULID: 01GHI...]
      U4[User D<br/>ULID: 01JKL...]
    end

    subgraph "Hash Function"
      HF[Consistent Hashing<br/>hash = Σ(ULID bytes) * 31<br/>shard = hash % 64]
    end

    subgraph "Client Shards"
      S0[Shard 0<br/>~1,562 users max]
      S1[Shard 1<br/>~1,562 users max]
      S31[Shard 31<br/>~1,562 users max]
      S63[Shard 63<br/>~1,562 users max]
    end

    U1 --> HF
    U2 --> HF
    U3 --> HF
    U4 --> HF
    HF --> S0
    HF --> S1
    HF --> S31
    HF --> S63
  end

  classDef user fill:#dbeafe,stroke:#2563eb,color:#111
  classDef hash fill:#fef3c7,stroke:#f59e0b,color:#111
  classDef shard fill:#f3e8ff,stroke:#9333ea,color:#111

  class U1,U2,U3,U4 user
  class HF hash
  class S0,S1,S31,S63 shard
```

### Message Processing Flow

```mermaid
sequenceDiagram
  autonumber
  participant C as Client
  participant WS as WSServer
  participant SH as ScalableHub
  participant MQ as Message Queue
  participant MW as MessageWorker
  participant DB as PostgreSQL
  participant R as Redis

  C->>WS: WebSocket message
  WS->>SH: HandleMessage(message, client)
  SH->>MQ: Queue MessageJob{type: "handle_message"}

  Note over MQ,MW: Async Processing
  MW->>MQ: Dequeue job
  MW->>SH: processMessage(message, client)

  alt Personal Message
    SH->>DB: Save personal message
    SH->>SH: SendToUserOptimized(recipient)
    SH->>R: Publish for distributed delivery
  else Group Message
    SH->>DB: Save group message
    SH->>SH: SendToRoomOptimized(roomID)
    SH->>R: Publish for distributed delivery
  end

  Note over SH: Local fanout to connected clients
  SH-->>C: Message delivered to recipients
```

### Connection Management

```mermaid
flowchart TB
  subgraph "ConnectionManager"
    subgraph "Connection Limits"
      TL[Total: 100K connections]
      UL[Per User: 5 connections]
      ML[Memory: 2GB limit]
    end

    subgraph "Monitoring"
      MM[Memory Monitor<br/>30s intervals]
      GC[Garbage Collection<br/>Automatic cleanup]
      ST[Connection Stats<br/>Real-time tracking]
    end

    subgraph "Enforcement"
      CA[CanAcceptConnection()<br/>Pre-connection check]
      AC[AddConnection()<br/>Track new connections]
      RC[RemoveConnection()<br/>Clean up on disconnect]
    end
  end

  TL --> CA
  UL --> CA
  ML --> MM
  MM --> GC
  CA --> AC
  AC --> ST
  RC --> ST

  classDef limit fill:#fef2f2,stroke:#ef4444,color:#111
  classDef monitor fill:#f0f9ff,stroke:#0ea5e9,color:#111
  classDef enforce fill:#f0fdf4,stroke:#22c55e,color:#111

  class TL,UL,ML limit
  class MM,GC,ST monitor
  class CA,AC,RC enforce
```

## Message Model and Events

The WebSocket communication uses an event envelope pattern for all messages:

**Event Envelope Format**: `{ "event": string, "data": object }`

### Core Message Types

From `internal/websocket/message.go`:

- `chat_message` - Personal and group text messages
- `file_message` - File attachments with metadata
- `typing_start/typing_stop` - Real-time typing indicators
- `read_receipt` - Message read confirmations
- `chat_focus/chat_blur` - User attention tracking
- `get_messages` - History pagination requests
- `messages_result` - Paginated message responses
- `error` - Error responses

### Message Examples

**Personal text message** (client → server):

```json
{
  "event": "chat_message",
  "data": { "chatType": "personal", "to": "<ULID>", "content": "Hello" }
}
```

**Group message** (client → server):

```json
{
  "event": "chat_message",
  "data": {
    "chatType": "group",
    "roomId": "<room_id>",
    "content": "Hello everyone"
  }
}
```

**History request** (client → server):

```json
{
  "event": "get_messages",
  "data": { "chatId": "<chat_id>", "cursor": "<ULID>", "limit": 25 }
}
```

**History response** (server → client):

```json
{
  "event": "messages_result",
  "data": {
    "messages": [
      /* message objects */
    ],
    "hasMore": true,
    "nextCursor": "<ULID>"
  }
}
```

**Read receipt** (client → server):

```json
{
  "event": "read_receipt",
  "data": { "chat_id": "<chat_id>", "last_read_message_id": "<ULID>" }
}
```

### Message Processing Decision Tree

```mermaid
flowchart TD
  A[Incoming WebSocket Message] --> B{Message Type}

  B -->|chat_message| C{Chat Type}
  C -->|personal| D[Save to DB<br/>SendPersonalMessage]
  C -->|group| E[Save to DB<br/>SendGroupMessage]

  B -->|typing_start/stop| F[HandleTypingIndicator<br/>Real-time broadcast]
  B -->|read_receipt| G[Batch Processing<br/>AddReadReceiptJob]
  B -->|get_messages| H[Fetch from DB<br/>HandleGetMessages]
  B -->|chat_focus/blur| I[Update Client State<br/>activeChat tracking]

  D --> J{Recipient Online?}
  J -->|Yes| K{Actively Viewing?}
  K -->|Yes| L[Mark as Read<br/>Real-time delivery]
  K -->|No| M[Mark as Delivered<br/>Push notification]
  J -->|No| N[Mark as Sent<br/>Store for offline]

  E --> O[SendToRoomOptimized<br/>Fan out to all members]
  O --> P[Redis Distribution<br/>Cross-node delivery]

  classDef message fill:#dbeafe,stroke:#2563eb,color:#111
  classDef process fill:#fef3c7,stroke:#f59e0b,color:#111
  classDef decision fill:#f3e8ff,stroke:#9333ea,color:#111
  classDef storage fill:#dcfce7,stroke:#16a34a,color:#111

  class A,D,E,F,G,H,I message
  class J,K,C,B decision
  class L,M,N,O,P process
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

## Deployment Strategies

### Configuration-Based Switching

The router automatically selects the appropriate hub implementation based on Redis availability:

```go
// From internal/websocket/router.go
func setupWebSocketRoutes(r *fiber.App, deps *deps.Dependencies) {
    if deps.RedisClient != nil {
        // Use ScalableHub for distributed deployment
        scalableHub := NewScalableHub(64, 16, deps.RedisClient, deps.ServerID)
        wsServer.SetHub(scalableHub)
        StartRedisSubscriber(deps.RedisClient, scalableHub, deps.ServerID)
    } else {
        // Use standard Hub for single-node deployment
        standardHub := NewHub()
        wsServer.SetHub(standardHub)
    }
}
```

### Single Instance Deployment (1K-10K Users)

**Recommended Setup**: Standard Hub with PostgreSQL

```yaml
# docker-compose.yml
version: "3.8"
services:
  app:
    image: witpeek-api:latest
    environment:
      - DATABASE_URL=postgresql://...
      # No REDIS_URL = uses standard Hub
    resources:
      limits:
        memory: 2G
        cpus: "2"
    ports:
      - "4000:4000"

  postgres:
    image: postgres:15
    environment:
      POSTGRES_DB: witpeek
    volumes:
      - postgres_data:/var/lib/postgresql/data
```

### Multi-Instance Deployment (10K+ Users)

**Recommended Setup**: ScalableHub with Redis clustering

```yaml
# docker-compose.yml
version: "3.8"
services:
  app:
    image: witpeek-api:latest
    replicas: 3
    environment:
      - DATABASE_URL=postgresql://...
      - REDIS_URL=redis://redis-cluster:6379
    resources:
      limits:
        memory: 4G
        cpus: "4"
    ports:
      - "4000-4002:4000"

  redis-cluster:
    image: redis:7-alpine
    command: redis-server --appendonly yes
    volumes:
      - redis_data:/data

  postgres:
    image: postgres:15
    environment:
      POSTGRES_DB: witpeek
    volumes:
      - postgres_data:/var/lib/postgresql/data
```

### Kubernetes Production Deployment

```yaml
# k8s-deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: witpeek-api
spec:
  replicas: 5
  selector:
    matchLabels:
      app: witpeek-api
  template:
    metadata:
      labels:
        app: witpeek-api
    spec:
      containers:
        - name: api
          image: witpeek-api:latest
          env:
            - name: DATABASE_URL
              valueFrom:
                secretKeyRef:
                  name: db-secret
                  key: url
            - name: REDIS_URL
              value: "redis://redis-cluster:6379"
          resources:
            requests:
              memory: "2Gi"
              cpu: "1000m"
            limits:
              memory: "4Gi"
              cpu: "4000m"
          ports:
            - containerPort: 4000
          readinessProbe:
            httpGet:
              path: /health
              port: 4000
            initialDelaySeconds: 10
            periodSeconds: 5
          livenessProbe:
            httpGet:
              path: /health
              port: 4000
            initialDelaySeconds: 30
            periodSeconds: 10

---
apiVersion: v1
kind: Service
metadata:
  name: witpeek-api-service
spec:
  selector:
    app: witpeek-api
  ports:
    - port: 80
      targetPort: 4000
  type: LoadBalancer

---
# Redis StatefulSet for distributed messaging
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: redis-cluster
spec:
  serviceName: redis-cluster
  replicas: 3
  selector:
    matchLabels:
      app: redis
  template:
    metadata:
      labels:
        app: redis
    spec:
      containers:
        - name: redis
          image: redis:7-alpine
          command: ["redis-server", "--appendonly", "yes"]
          resources:
            requests:
              memory: "1Gi"
              cpu: "500m"
            limits:
              memory: "2Gi"
              cpu: "1000m"
          volumeMounts:
            - name: redis-data
              mountPath: /data
  volumeClaimTemplates:
    - metadata:
        name: redis-data
      spec:
        accessModes: ["ReadWriteOnce"]
        resources:
          requests:
            storage: 10Gi
```

### Performance Tuning by Scale

#### Small Scale (1K-5K Users)

```go
// Optimized settings for small deployments
hub := NewScalableHub(16, 4, redisClient, nodeID)  // Fewer shards/workers
connectionManager := NewConnectionManager(ConnectionLimits{
    MaxTotalConnections:   25000,
    MaxConnectionsPerUser: 5,
    MaxMemoryUsage:        512 * 1024 * 1024, // 512MB
})
```

#### Medium Scale (5K-20K Users)

```go
// Balanced settings for medium deployments
hub := NewScalableHub(32, 8, redisClient, nodeID)
connectionManager := NewConnectionManager(ConnectionLimits{
    MaxTotalConnections:   100000,
    MaxConnectionsPerUser: 5,
    MaxMemoryUsage:        1 * 1024 * 1024 * 1024, // 1GB
})
```

#### Large Scale (20K+ Users)

```go
// Full settings for large deployments
hub := NewScalableHub(64, 16, redisClient, nodeID)  // Default settings
connectionManager := NewConnectionManager(DefaultConnectionLimits())
```

## Observability and Monitoring

### Key Metrics to Track

#### Connection Metrics

```go
// ScalableHub provides comprehensive connection stats
totalConnections := hub.GetTotalConnectionCount()
onlineUsers := hub.GetOnlineUserCount()
onlineUsersList := hub.GetOnlineUsers()
userConnections := hub.GetUserConnectionCount(userID)

// Connection Manager provides limit enforcement stats
totalConns, uniqueUsers := connectionManager.GetConnectionStats()
```

#### Performance Metrics

- **Message Throughput**: Messages/second processed by workers
- **Queue Depth**: `len(messageQueue)` and `len(readReceiptQueue)`
- **Worker Utilization**: Jobs processed per worker
- **Shard Distribution**: Connections per shard for load balancing
- **Memory Usage**: Via `runtime.MemStats` with automatic GC monitoring

#### Database Metrics

- **Message Save Latency**: Time to persist messages
- **Read Receipt Batch Size**: Average receipts processed per batch
- **Connection Pool Utilization**: Active/idle database connections
- **Query Performance**: Slow query detection for message history

#### Redis Metrics (Multi-Node)

- **Pub/Sub Latency**: Time from publish to delivery
- **Cross-Node Message Volume**: Distributed message count
- **Redis Connection Health**: Connection drops and reconnections
- **Message Distribution**: Even spread across server instances

### Monitoring Dashboard Example

```mermaid
flowchart TB
  subgraph "Real-time Metrics Dashboard"
    subgraph "Connection Health"
      CM[Total Connections: 45,230]
      OU[Online Users: 12,450]
      SL[Shards Load: Balanced ✅]
    end

    subgraph "Message Processing"
      MPS[Messages/sec: 1,250]
      QD[Queue Depth: 234/20K]
      WU[Worker Utilization: 78%]
    end

    subgraph "System Resources"
      MEM[Memory: 1.2GB/2GB ✅]
      CPU[CPU: 45% ✅]
      DB[DB Pool: 12/50 ✅]
    end

    subgraph "Error Rates"
      ER[Connection Errors: 0.1%]
      MF[Message Failures: 0.05%]
      TO[Timeouts: 0.2%]
    end
  end

  classDef healthy fill:#dcfce7,stroke:#16a34a,color:#111
  classDef warning fill:#fef3c7,stroke:#f59e0b,color:#111
  classDef critical fill:#fef2f2,stroke:#ef4444,color:#111

  class CM,OU,SL,MPS,MEM,CPU,DB healthy
  class QD,WU warning
```

### Health Check Implementation

```go
// Health endpoint for load balancer checks
func (ws *WSServer) HealthCheck() map[string]interface{} {
    hub := ws.GetHub()
    connectionManager := ws.GetConnectionManager()

    totalConnections := hub.GetTotalConnectionCount()
    onlineUsers := hub.GetOnlineUserCount()
    totalConns, uniqueUsers := connectionManager.GetConnectionStats()

    var m runtime.MemStats
    runtime.ReadMemStats(&m)

    return map[string]interface{}{
        "status": "healthy",
        "connections": map[string]interface{}{
            "total": totalConnections,
            "online_users": onlineUsers,
            "manager_total": totalConns,
            "unique_users": uniqueUsers,
        },
        "memory": map[string]interface{}{
            "allocated_mb": m.Alloc / (1024 * 1024),
            "sys_mb": m.Sys / (1024 * 1024),
            "gc_cycles": m.NumGC,
        },
        "timestamp": time.Now(),
    }
}
```

### Alerting Thresholds

- **Connection Limits**: Alert at 80% of MaxTotalConnections
- **Memory Usage**: Alert at 75% of MaxMemoryUsage
- **Queue Depth**: Alert if messageQueue > 15K (75% full)
- **Worker Saturation**: Alert if all workers busy for >30s
- **Database Latency**: Alert if message save time > 100ms
- **Redis Connectivity**: Alert on pub/sub failures

## Security and Rate Limiting

### Connection Security

- **JWT Authentication**: Required `token` query parameter on WebSocket upgrade
- **Token Validation**: Verify token signature and expiration before connection
- **User Authorization**: Ensure users can only access their authorized chats
- **Connection Limits**: Automatic enforcement via ConnectionManager

### Message Security

```go
// Input validation and sanitization
func (ws *WSServer) ValidateMessage(message Message) error {
    // Validate message size (8KB limit)
    if len(message.Content) > maxMessageSize {
        return errors.New("message too large")
    }

    // Sanitize content to prevent XSS
    message.Content = html.EscapeString(message.Content)

    // Validate recipient access
    if message.To != nil {
        if !ws.CanUserAccessChat(message.From, *message.To) {
            return errors.New("unauthorized recipient")
        }
    }

    return nil
}
```

### Rate Limiting Strategy

```mermaid
flowchart TB
  subgraph "Rate Limiting Layers"
    subgraph "Connection Level"
      CL[Connection Limits<br/>5 per user max]
      CT[Connection Timeout<br/>5 min inactive]
      IT[Idle Timeout<br/>30 min no activity]
    end

    subgraph "Message Level"
      MS[Message Size<br/>8KB max]
      MR[Message Rate<br/>100/min per user]
      BR[Burst Rate<br/>10/sec max]
    end

    subgraph "Resource Level"
      ML[Memory Limit<br/>2GB total]
      QL[Queue Limits<br/>20K message buffer]
      WL[Worker Limits<br/>16 max workers]
    end
  end

  classDef limit fill:#fef2f2,stroke:#ef4444,color:#111
  classDef throttle fill:#fef3c7,stroke:#f59e0b,color:#111
  classDef resource fill:#f0f9ff,stroke:#0ea5e9,color:#111

  class CL,CT,IT limit
  class MS,MR,BR throttle
  class ML,QL,WL resource
```

## Migration from Channels to Kafka

The current message queue implementation using Go channels can be seamlessly upgraded to Kafka:

### Current Implementation

```go
// Current: In-memory channels
messageQueue := make(chan MessageJob, 20000)

// Usage
select {
case h.messageQueue <- job:
    // Message queued successfully
default:
    // Queue full, process synchronously
    h.processMessage(message, sender)
}
```

### Kafka Migration Path

```go
// Phase 1: Parallel implementation
type ScalableHub struct {
    // Keep existing channels for fallback
    messageQueue chan MessageJob

    // Add Kafka components
    kafkaProducer *kafka.Producer
    kafkaEnabled  bool
}

// Phase 2: Configuration-based switching
func (h *ScalableHub) HandleMessage(message Message, sender *Client) {
    job := MessageJob{...}

    if h.kafkaEnabled {
        h.sendToKafka(job)
    } else {
        h.sendToChannel(job)
    }
}

// Phase 3: Kafka implementation
func (h *ScalableHub) sendToKafka(job MessageJob) {
    jobBytes, _ := json.Marshal(job)
    partition := int(job.UserID.String()[0]) % numPartitions

    h.kafkaProducer.Produce(&kafka.Message{
        TopicPartition: kafka.TopicPartition{
            Topic:     &messageTopic,
            Partition: partition,
        },
        Key:   []byte(job.UserID.String()),
        Value: jobBytes,
    }, nil)
}
```

### Kafka Benefits

- **Persistence**: Messages survive server restarts
- **Horizontal Scaling**: Multiple consumers across instances
- **Ordered Processing**: Per-partition message ordering
- **Replay Capability**: Reprocess messages for debugging
- **Backpressure Handling**: Better than memory channels at scale

## Quick Reference

### Connection

```bash
# WebSocket connection
wss://<host>/ws?token=<JWT>

# Event envelope format
{ "event": "event_type", "data": { /* event data */ } }
```

### Core Events

- **Messaging**: `chat_message`, `file_message`
- **Real-time**: `typing_start`, `typing_stop`, `read_receipt`
- **Navigation**: `chat_focus`, `chat_blur`
- **History**: `get_messages`, `messages_result`
- **System**: `error`

### Configuration Examples

```go
// Small scale (1K-5K users)
hub := NewScalableHub(16, 4, nil, "")
limits := ScaledConnectionLimits(5000)

// Medium scale (5K-20K users)
hub := NewScalableHub(32, 8, redisClient, nodeID)
limits := ScaledConnectionLimits(20000)

// Large scale (20K+ users)
hub := NewScalableHub(64, 16, redisClient, nodeID)
limits := DefaultConnectionLimits()
```

### Performance Targets

| Scale  | Users  | Connections | Memory | CPU      | Nodes |
| ------ | ------ | ----------- | ------ | -------- | ----- |
| Small  | 1K-5K  | 5K-25K      | 512MB  | 1-2 vCPU | 1     |
| Medium | 5K-20K | 25K-100K    | 1-2GB  | 2-4 vCPU | 1-2   |
| Large  | 20K+   | 100K+       | 2-4GB  | 4-8 vCPU | 3+    |

### Default Limits

- **Message Size**: 8KB maximum
- **Connections per User**: 5 devices
- **Total Connections**: 100K (configurable)
- **Memory Limit**: 2GB (with automatic GC)
- **Ping Interval**: 36 seconds
- **Pong Timeout**: 60 seconds
- **History Page Size**: 25 messages
