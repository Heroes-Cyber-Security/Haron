# Haron

<img width="2880" height="1800" alt="image" src="https://github.com/user-attachments/assets/3a0e3fa6-4ade-4e94-8738-8c8dd5806e71" />

DX-first infrastructure for blockchain CTF challenges.

## Developer Features
- Python as challenge runtime
- Foundry-native
- Memory-efficient
- Modular microservices
- Auth via CTFd, rCTF or loginless sessions (browser generated UUID)
- Telegram notification
- Dynamic flag by default, static flag by choice
- Smaller runtime disk size

## Auth Modes

`CTF_PLATFORM` selects how a player is identified.

- `ctfd` and `rctf` ask the player for an access token from your CTF platform
- `loginless` asks for nothing. The browser generates a UUID session id, keeps
  it in localStorage, and the manager accepts it as the player identity

Loginless mode is for workshops, practice deployments and anything that should
not depend on a CTF platform. There is no `CTF_BASE` to configure.

```env
CTF_PLATFORM=loginless
```

A copy and paste deployment of loginless mode lives in
[`template/`](template/). It carries one compose file and one example challenge.

```bash
cp -r template my-ctf
cd my-ctf && docker compose up -d
```

## Challenge Capabilities
- Only EVM (for now)
- Normal single-chain vulns
- Cross-chain challenges
- MEV attack/strategy challenges
- Timetravel
- Custom precompiles
- Better isolation for Python-related shenanigans

## Soon :0
- Custom node
- Discord notification
