# 🔔 Firebase Push Notification Setup Guide

## 📋 Prerequisites

1. Google/Firebase account
2. Chrome browser for testing
3. WitPeek API running locally

## 🚀 Step 1: Create Firebase Project

1. Go to [Firebase Console](https://console.firebase.google.com)
2. Click "Create a project" or "Add project"
3. Enter project name (e.g., "witpeek-notifications")
4. Choose your settings (Analytics optional for notifications)
5. Create the project

## 🔧 Step 2: Enable Cloud Messaging

1. In your Firebase project, go to **Project Settings** (gear icon)
2. Click on the **Cloud Messaging** tab
3. Note down your **Server key** (legacy, but still works)
4. Under **Web configuration**, note your **Web API key**

## 🗝️ Step 3: Generate Service Account Key

1. In Firebase Console, go to **Project Settings** → **Service Accounts**
2. Click **"Generate new private key"**
3. Download the JSON file
4. Save it as `firebase-service-account.json` in your `config/` folder

## 🔑 Step 4: Get VAPID Key

1. In Firebase Console, go to **Project Settings** → **Cloud Messaging**
2. In the **Web configuration** section, click **"Generate key pair"**
3. Copy the **Key pair** (VAPID key)

## ⚙️ Step 5: Configure Environment Variables

Edit your `.env` file:

```bash
###################################
## FIREBASE CLOUD MESSAGING (FCM)
###################################
FCM_PROJECT_ID=your-firebase-project-id
FCM_SERVICE_ACCOUNT_KEY=config/firebase-service-account.json
```

Replace `your-firebase-project-id` with your actual Firebase project ID.

## 🌐 Step 6: Configure Web Client

1. Open `test-notifications.html`
2. Replace the Firebase config with your project's config:

```javascript
const firebaseConfig = {
  apiKey: "your-web-api-key",
  authDomain: "your-project.firebaseapp.com",
  projectId: "your-firebase-project-id",
  storageBucket: "your-project.appspot.com",
  messagingSenderId: "your-sender-id",
  appId: "your-app-id",
};
```

3. Replace `YOUR_VAPID_KEY` with your VAPID key:

```javascript
const token = await getToken(messaging, {
  vapidKey: "your-vapid-key-here",
});
```

## 🌐 Step 7: Configure Service Worker

1. Open `firebase-messaging-sw.js`
2. Replace the Firebase config with the same config as above

## 🧪 Step 8: Test the Setup

1. Start your API server:

```bash
go run cmd/main.go
```

2. Open `test-notifications.html` in Chrome:

```bash
# If you have a simple HTTP server
python3 -m http.server 8080
# Then visit: http://localhost:8080/test-notifications.html

# Or just open the file directly in Chrome
open test-notifications.html
```

3. Follow the testing steps in the web interface:
   - Click "Enable Push Notifications"
   - Allow notification permission
   - Copy your device token
   - Register device with API
   - Send test notification
   - Create test posts/comments

## 🔍 Where to Find Firebase Config Values

### In Firebase Console:

1. **Project Settings** → **General** tab:

   - Project ID
   - Web API Key
   - App ID

2. **Project Settings** → **Cloud Messaging** tab:
   - Server Key (legacy)
   - VAPID Key (Web Push certificates)
   - Sender ID

### Your Firebase Config should look like:

```javascript
const firebaseConfig = {
  apiKey: "AIzaSyBxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
  authDomain: "your-project.firebaseapp.com",
  projectId: "your-project-12345",
  storageBucket: "your-project-12345.appspot.com",
  messagingSenderId: "123456789012",
  appId: "1:123456789012:web:abcdef1234567890",
};
```

## ✅ Testing Checklist

- [ ] Firebase project created
- [ ] Service account key downloaded
- [ ] Environment variables configured
- [ ] Web client Firebase config updated
- [ ] VAPID key added to client
- [ ] Service worker Firebase config updated
- [ ] API server starts without FCM errors
- [ ] Browser allows notifications
- [ ] Device token generated successfully
- [ ] Device registration works
- [ ] Test notifications are received
- [ ] Post creation triggers notifications
- [ ] Comment creation triggers notifications

## 🐛 Troubleshooting

### FCM Service Not Available

- Check `.env` file has correct `FCM_PROJECT_ID`
- Verify service account JSON file exists at specified path
- Check API server logs for FCM initialization errors

### No Device Token Generated

- Ensure VAPID key is correct in web client
- Check browser console for errors
- Verify Firebase config in both HTML and service worker

### Notifications Not Received

- Check if notifications are blocked in browser settings
- Verify device token is registered with API
- Check API server logs for FCM sending errors
- Test with the test notification endpoint first

### Background Notifications Not Working

- Ensure service worker is properly registered
- Check service worker console for errors
- Verify Firebase config in service worker matches web app

## 📱 Production Notes

1. **Security**: Never expose service account keys in client-side code
2. **HTTPS**: Web push notifications require HTTPS in production
3. **Domains**: Configure authorized domains in Firebase Console
4. **Rate Limits**: Be aware of FCM rate limits and quotas
5. **Analytics**: Consider enabling Firebase Analytics for notification tracking

## 🎯 Next Steps

Once basic notifications work:

1. Test with real user registration/login
2. Test post and comment notifications with multiple users
3. Verify notification cleanup is working (check logs after 24 hours)
4. Consider adding notification preferences for users
5. Implement notification badge counts
6. Add deep linking for notification actions
