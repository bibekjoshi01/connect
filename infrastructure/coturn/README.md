# TURN reference

`turnserver.conf.example` is a retained reference for later STUN/TURN work.
It is not started, generated or tested by the backend workflow. Authentication
requires PostgreSQL only; no TURN credentials belong in the backend `.env`.

Reachable addresses, TLS, credential issuance, peer restrictions, resource limits,
NAT behavior and real-device validation require review at the media/network stage.
No public TURN infrastructure or calling integration is configured here.
