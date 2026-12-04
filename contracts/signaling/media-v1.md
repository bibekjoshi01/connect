# Foreground relayed voice v1

Connect implements its own native VoIP pipeline. This first voice transport uses
an authenticated WSS relay on the existing API process. TLS protects each leg;
**this is not end-to-end encryption**. The server is trusted with audio. It never
records/logs media, and no audio is stored in PostgreSQL. UDP/ICE/STUN/TURN and
UDP calling is not part of this transport. TCP head-of-line blocking can
increase delay on poor networks; transport is replaceable behind client interfaces.

After a signaling call is accepted and microphone permission/audio initialization
succeed, each participant opens `GET /v1/calls/{call_id}/media` with header-only
Bearer authentication and subprotocol `connect.media.v1`. Same HTTPS, no-browser
Origin/no-query/no-redirect policies as signaling. Authorization must match the
exact live signaling connection's session, not merely the CIDN. Third parties,
unknown/ended calls and stale/replaced sessions cannot attach; duplicate media
connections are rejected. No extra database schema, environment key or open port.

The server sends text `{"type":"ready"}` on the media socket. When both peers
attach, signaling publishes `connected` with a new version and a four-hour absolute
call limit. This means both native media transports are attached, not guaranteed
acoustic quality. The UI must also initialize local audio and observe incoming
packets before claiming a working audio path. Acceptance alone is not connectivity.
`hangup` applies to accepted or connected calls. An established media/signaling interruption opens a fixed ten-second same-session resumption window (see signaling contract). Revocation or malformed media ends the call immediately. The four-hour limit ends with `hangup`.

## Wire profile

Each WebSocket binary message is exactly one 172-byte constrained RTP v2 packet:
12-byte header followed by 160 G.711 PCMU bytes (8 kHz, mono, 20 ms). Payload type
0; marker bit permitted. No padding, extensions, CSRCs, RTCP or comfort-noise packets.
SSRC is a nonzero random uint32 chosen once per sender/media connection. Resumption starts a fresh random RTP epoch and discards the old jitter queue. Initial sequence and
timestamp are random; sequence increments by one, timestamp by 160 modulo their
16/32-bit ranges, including muted frames. Header fields use network byte order.
The native codec follows G.711 mu-law; packet handling follows this constrained
[RFC 3550](https://www.rfc-editor.org/rfc/rfc3550.html)/
[RFC 3551](https://www.rfc-editor.org/rfc/rfc3551.html) profile, not a general RTP stack.

No raw PCM, credentials, keys, call IDs or JSON belong in binary payloads. The
server checks size/header/SSRC, rejects replayed/backward sequence or inconsistent
timestamp changes, and forwards only to the other participant in the same connected
call. Frames received before both sides attach are dropped, never queued for replay.

## Bounds and lifecycle

At most one media socket per active signaling peer and two per call. Binary reads
are limited to 172 bytes; malformed/text frames close the socket. At most 100
frames/second per sender. Forward queues hold six frames and discard the oldest
on overflow. Writes and pings have deadlines; stalled senders (no frame for five
seconds), slow receivers open bounded resumption; unavailable/revoked sessions terminate the call.
Validate sessions at least every two seconds; avoid database queries per audio
frame. Signaling identity/call ownership is rechecked under the hub lock for every
forward. Media cannot outlive the accepted call or its signaling connection.

Microphone capture occurs only after explicit call action and runtime permission;
mute transmits encoded silence, and stop/hangup/logout/service loss releases audio resources. Background capture requires an active Android foreground call service and prior local consent. Android native AudioRecord/AudioTrack own capture/playback and OS voice
routing/preprocessing. C++ owns our codec, RTP packetization, bounded jitter buffer
and loss concealment. No audio files, plaintext fallbacks or custom cryptography.
Nginx must upgrade `/v1/calls/.../media` as well as `/v1/signaling`.
