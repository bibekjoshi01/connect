# Push delivery v1

Authenticated `PUT /v1/me/push-token` takes exactly `{"token":"FCM registration token"}`
and returns 204. `DELETE /v1/me/push-token` unregisters the current session (204).
401 means expired/revoked session; 400 invalid input; 503 unavailable. Tokens are
20–4096 visible ASCII bytes. Never log or return them. Each session has one device
address. Account-first locking rechecks registration authority; logout/recovery/
new login makes the old address ineligible immediately. Expired-session cleanup
cascades its registration. Apply migration 2; never edit the applied baseline.

With FCM configured, an online caller can invite an offline registered callee.
The API retains a bounded pending invite for its original 30-second deadline and
sends a high-priority data-only wakeup: kind, call_id, caller cidn/username and UTC
deadline. A wakeup grants no authority. The receiving app must restore and validate
its own account/session and attach signaling before accepting. Only that same
session can adopt the pending invite. No session token, audio or key enters push.
Expired/cancelled/replaced calls cannot be accepted. Push delivery and full-screen
presentation depend on Android/Google Play services, notification permissions and
OS settings; Android force-stop disables delivery until the app is opened again.

`FCM_PROJECT_ID` and an absolute `FCM_CREDENTIALS_FILE` path configure the sender.
Keep the service-account JSON on the VPS, private to the service user. Neither
credential contents nor error responses are logged. Without configuration, online
calling works but offline wakeup is unavailable; release readiness must report it.
The client Firebase configuration is public project metadata, separate from the
server's private service-account file. Configure both during deployment.
