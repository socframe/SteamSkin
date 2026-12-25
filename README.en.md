# SteamSkin

[Русский](README.md) · [Full guide (Russian)](docs/GUIDE.ru.md) · [Privacy](PRIVACY.md) · [Changelog](CHANGELOG.md)

**A mod for the real Steam client on Windows**: custom profile banner, background, avatar frame, name color and status, plugins, launcher themes, points for daily tasks and a cosmetics shop. Steam and game files are not replaced. Other people's customizations are visible only to those who also use the mod.

![SteamSkin launcher](docs/img/launcher-profile.png)

> **Disclaimer.** This is an unofficial project, not affiliated with or endorsed by Valve. "Steam" is a trademark of Valve Corporation. The mod only changes how the client looks and does not touch games, but Valve does not support such mods and a Steam update can break it. Use at your own risk.

## Features

- **Profile:** banner, background (GIF supported), avatar frame, name color and gradient, status, rain/snow/stars effect.
- **Sharing:** friends who use the mod see your profile; everyone else sees plain Steam. Shareable profile card link.
- **Plugins:** one-click catalog (liquid glass, neon, seasonal particles, click effects, fonts and more), your own JS/CSS plugins.
- **Launcher:** themes, password lock, streamer mode, project news and polls.
- **Points and shop:** daily quests, weekly chest, goals, cosmetics for points.
- **For the server operator:** an admin panel and a separate Telegram bot (reports with inline buttons, bans, announcements, polls, audit log).

## Install (Windows)

1. Download `SteamSkin-<version>.zip` from [Releases](../../releases) and compare its SHA-256 with `SHA256SUMS.txt`: `certutil -hashfile SteamSkin-<version>.zip SHA256`
2. Unzip and run `SteamSkin.exe`. It is not code-signed, so Windows SmartScreen may warn you ("More info" → "Run anyway"), and some antivirus products may flag it because it controls another program. The source is open and releases are built from it by GitHub Actions.
3. Click **"Запустить" (Launch)**. If Steam is already running, click once more to restart it with the mod.

The interface is currently in Russian.

## Sharing and the server

To see each other's customizations you need a shared server (a free Cloudflare Worker): either the project's public server (`https://YOUR-SERVER.workers.dev`, may be baked into the release) or your own (see the [guide](docs/GUIDE.ru.md), about 10 minutes). What the server stores is described in [PRIVACY.md](PRIVACY.md).

## Build from source

```
cd app
go vet ./... && go test ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui" -o SteamSkin.exe .
```

Bake in a server address: `-ldflags "-H windowsgui -X main.DefaultAPI=https://..."`.

## License

[MIT](LICENSE).
