Required env vars:
- CTF_PLATFORM (ctfd, rctf or loginless)
- CTF_BASE (required for ctfd and rctf, ignored for loginless)
- RPC_PUBLIC_HOST (public host players reach the RPC endpoints on)
- TELEGRAM_API_KEY (optional)
- TELEGRAM_CHAT_ID

`CTF_PLATFORM=loginless` skips the platform call entirely. Players are
identified by a UUID the webui generates and keeps in localStorage.
