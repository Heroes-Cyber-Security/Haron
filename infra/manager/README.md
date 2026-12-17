Required env vars:
- CTF_PLATFORM (ctfd, rctf or loginless)
- CTF_BASE (required for ctfd and rctf, ignored for loginless)
- RPC_PUBLIC_HOST (public host players reach the RPC endpoints on)
- TELEGRAM_API_KEY (optional)
- TELEGRAM_CHAT_ID

`CTF_PLATFORM=loginless` skips the platform call entirely. Players are
identified by a UUID the webui generates and keeps in localStorage.

## Block timing during launch

When a chain omits `block_time`, Anvil mines each setup transaction immediately.
The manager starts one-second interval mining before taking the initial rewind
checkpoint and returning the instance to the player.

If `start()` waits for empty blocks, depends on block timestamps, or needs
transactions grouped into a block, set `block_time: 1` or another positive
interval in seconds on that chain in `config.yaml`. Explicit intervals apply
throughout setup and gameplay. An explicit `block_time: 0` keeps mining on demand.
