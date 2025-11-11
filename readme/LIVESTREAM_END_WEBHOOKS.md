# Livestream End & Webhooks Implementation

## Overview

This implementation provides stream lifecycle management with GetStream.io webhook integration to handle abrupt disconnections and ensure data consistency.

---

## 🎯 Features Implemented

### 1. End Stream Endpoint

**Endpoint:** `POST /livestreams/:streamId/end`

Allows the stream host to manually end their livestream.

**Features:**

- ✅ Verifies user is the stream host
- ✅ Checks stream is not already ended
- ✅ Updates stream status to `ended`
- ✅ Calculates and returns stream statistics
- ✅ Logs final metrics (duration, viewers, engagement)

**Request:**

```bash
POST /api/livestreams/{streamId}/end
Authorization: Bearer {token}
```

**Response:**

```json
{
  "message": "Live stream ended successfully",
  "stream_id": "01HXY...",
  "duration": 3600,
  "total_views": 1250,
  "peak_viewers": 340,
  "viewer_count": 0,
  "like_count": 89,
  "comment_count": 456
}
```

---

### 2. GetStream Webhooks

Four webhook endpoints to handle GetStream.io callbacks:

#### a. Stream Started (`POST /webhooks/stream-started`)

**Triggered:** When host starts broadcasting
**Action:** Updates stream status to `live`

#### b. Stream Ended (`POST /webhooks/stream-ended`) ⭐

**Triggered:** When stream ends (normal or abrupt)
**Action:** Updates stream status to `ended`
**Use Case:** Handles crashes, disconnections, network issues

#### c. Viewer Joined (`POST /webhooks/viewer-joined`)

**Triggered:** When viewer joins via GetStream
**Action:** Logs for monitoring (join endpoint handles tracking)

#### d. Viewer Left (`POST /webhooks/viewer-left`) ⭐

**Triggered:** When viewer leaves (normal or abrupt)
**Action:** Decrements viewer count
**Use Case:** Handles browser crashes, app kills, network drops

---

## 🔒 Security

### Webhook Signature Verification

All webhooks verify GetStream signatures using HMAC-SHA256:

```go
X-Signature: {hmac_sha256_hex}
```

**Process:**

1. Extract `X-Signature` header from request
2. Hash request body with GetStream API secret
3. Compare signatures using constant-time comparison
4. Reject if mismatch

**Configuration:**

```env
GET_STREAM_API_SECRET=your_secret_here
```

---

## 📊 Stream Lifecycle Flow

```
┌─────────────┐
│  SCHEDULED  │
└──────┬──────┘
       │
       │ (host starts OR webhook: stream-started)
       ▼
┌─────────────┐
│    LIVE     │◄─── Viewers join/leave
└──────┬──────┘
       │
       │ (host ends OR webhook: stream-ended OR abrupt end)
       ▼
┌─────────────┐
│   ENDED     │
└─────────────┘
```

---

## 🔄 Handling Abrupt Disconnections

### Problem

- Host loses connection (crash, network, battery)
- Viewers still think stream is live
- Viewer count incorrect

### Solution

**GetStream Webhook: `call.ended`**

```javascript
// GetStream automatically detects:
- Host disconnection
- Network timeout (no heartbeat)
- App/browser crash
- Device power loss

// Then calls webhook:
POST /webhooks/stream-ended
{
  "type": "call.ended",
  "call": {"id": "stream_01HXY..."},
  ...
}

// Our backend:
1. Receives webhook
2. Verifies signature
3. Updates DB: status = 'ended'
4. Logs metrics
```

### Viewer Disconnections

**GetStream Webhook: `call.member_left`**

```javascript
// Detects:
- Viewer browser crash
- App killed
- Network drop
- Tab closed without leave API call

// Our webhook handler:
1. Decrements viewer_count
2. Updates metrics
3. Prevents stuck "ghost viewers"
```

---

## 🛠️ GetStream Dashboard Setup

### 1. Enable Webhooks

1. Go to GetStream Dashboard
2. Navigate to **Settings → Webhooks**
3. Add webhook URL: `https://your-api.com/livestreams/webhooks/stream-ended`
4. Enable events:
   - ✅ `call.ended`
   - ✅ `call.live_started`
   - ✅ `call.member_added`
   - ✅ `call.member_left`
5. Save webhook secret to environment

### 2. Configure Events

```yaml
Events to Enable:
  - call.ended # Stream ends (normal/abrupt)
  - call.live_started # Stream goes live
  - call.member_added # Viewer joins
  - call.member_left # Viewer leaves (normal/abrupt)
```

### 3. Test Webhooks

Use GetStream's webhook testing tool:

```bash
# Simulate stream ended
curl -X POST https://your-api.com/livestreams/webhooks/stream-ended \
  -H "X-Signature: test_signature" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "call.ended",
    "call": {"id": "stream_01HXY...", "type": "livestream"},
    "created_at": "2025-11-11T10:00:00Z"
  }'
```

---

## 📝 API Usage Examples

### Host Ends Stream Manually

```javascript
// Host clicks "End Stream" button
const endStream = async (streamId) => {
  const response = await fetch(`/api/livestreams/${streamId}/end`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${hostToken}`,
    },
  });

  const stats = await response.json();
  console.log("Stream Stats:", stats);
  // {
  //   duration: 3600,
  //   total_views: 1250,
  //   peak_viewers: 340,
  //   like_count: 89,
  //   comment_count: 456
  // }
};
```

### Handling Abrupt Disconnection (Automatic)

```javascript
// No code needed! GetStream handles it:

// Scenario: Host's browser crashes
1. GetStream detects no heartbeat (30s timeout)
2. Fires webhook: call.ended
3. Our backend updates DB
4. Frontend polls and sees status='ended'
5. Shows "Stream ended" message to viewers

// Frontend polling (optional):
setInterval(async () => {
  const stream = await fetch(`/api/livestreams/${streamId}`);
  const data = await stream.json();

  if (data.status === 'ended') {
    showStreamEndedUI();
    leaveCall();
  }
}, 10000); // Check every 10 seconds
```

---

## 🧪 Testing Scenarios

### Test 1: Normal End

```bash
# Host ends stream normally
POST /api/livestreams/{streamId}/end
Authorization: Bearer {host_token}

# Expected:
✅ Status updated to 'ended'
✅ Stats returned
✅ Logs show final metrics
```

### Test 2: Abrupt Host Disconnect

```bash
# Simulate: Kill host's browser/app

# Expected flow:
1. GetStream detects disconnect (30s)
2. Webhook fired: POST /webhooks/stream-ended
3. Backend verifies signature
4. Status updated to 'ended'
5. Viewers see "stream ended"
```

### Test 3: Abrupt Viewer Disconnect

```bash
# Simulate: Kill viewer's browser

# Expected flow:
1. GetStream detects disconnect
2. Webhook fired: POST /webhooks/viewer-left
3. Viewer count decremented
4. No ghost viewers
```

### Test 4: Invalid Signature

```bash
# Malicious webhook attempt
POST /webhooks/stream-ended
X-Signature: fake_signature
Body: {...}

# Expected:
❌ 400 Bad Request
❌ Log: "Invalid GetStream webhook signature"
```

---

## 📊 Monitoring & Logs

### Success Logs

```json
{
  "level": "INFO",
  "message": "Live stream ended",
  "stream_id": "01HXY...",
  "host_id": "01ABC...",
  "duration_sec": "3600",
  "peak_viewers": "340",
  "total_views": "1250"
}
```

### Webhook Logs

```json
{
  "level": "INFO",
  "message": "Stream marked as ended via webhook",
  "stream_id": "01HXY...",
  "call_id": "stream_01HXY...",
  "reason": "getstream_call_ended"
}
```

### Error Logs

```json
{
  "level": "WARN",
  "message": "Invalid GetStream webhook signature",
  "action": "webhook_stream_ended"
}
```

---

## 🔧 Environment Variables

```env
# GetStream Configuration
GET_STREAM_API_KEY=your_api_key
GET_STREAM_API_SECRET=your_api_secret  # Used for webhook signature verification
```

---

## 📋 Database Updates

### Stream Status Changes

```sql
-- Manual end by host
UPDATE live_streams
SET
  status = 'ended',
  end_time = NOW(),
  updated_at = NOW()
WHERE id = $1;

-- Webhook end (abrupt)
-- Same update, triggered by webhook
```

### Viewer Count Updates

```sql
-- Viewer leaves (webhook)
UPDATE live_streams
SET
  viewer_count = GREATEST(viewer_count - 1, 0),
  updated_at = NOW()
WHERE id = $1;
```

---

## ✅ Benefits

1. **Resilience**: Handles network failures, crashes, battery deaths
2. **Accuracy**: Viewer counts always accurate (no ghost viewers)
3. **User Experience**: Viewers know when stream truly ends
4. **Analytics**: Accurate stream duration and engagement metrics
5. **Security**: Signed webhooks prevent spoofing
6. **Monitoring**: Comprehensive logging for debugging

---

## 🚀 Next Steps

1. ✅ **Implemented**: End stream + webhooks
2. 🔜 **To Do**:
   - Comments (add/get/delete/pin)
   - Likes (like/unlike)
   - Stream discovery
   - Viewer list
   - Premium stream access control

---

## 🎉 Summary

Your livestream system now gracefully handles:

- ✅ Normal stream endings (host clicks "End")
- ✅ Abrupt stream endings (crashes, disconnects)
- ✅ Accurate viewer counts (no ghost viewers)
- ✅ Secure webhook verification
- ✅ Complete analytics and logging

Streams are production-ready and resilient! 🚀
