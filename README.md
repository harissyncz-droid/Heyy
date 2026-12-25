# SHADOW MUSIC

A Telegram bot that plays music in group voice chats. The bot, the playback
engine and the downloader (yt-dlp) run as one program. A normal Telegram **user
account** (the "assistant") joins the voice chat, because bots cannot.

## Deploy on Railway

### 1. Get your values

- `BOT_TOKEN`: from [@BotFather](https://t.me/BotFather).
- `API_ID`, `API_HASH`: from [my.telegram.org](https://my.telegram.org).
- `ASSISTANT_SESSION`: a Kurigram/Pyrogram session string for a **spare**
  account. On Android you can create it in Termux:

```bash
pkg install python
pip install kurigram
python -c "from pyrogram import Client
with Client('a', api_id=int(input('API_ID: ')), api_hash=input('API_HASH: '), in_memory=True) as app: print(app.export_session_string())"
```

Anyone with this string controls the account. Use it in one place only.

### 2. Put the code in a private GitHub repository

Create an empty private repository on github.com. Unzip the project, then from
its folder (in Termux: `pkg install git`):

```bash
git init
git add .
git commit -m "SHADOW MUSIC"
git branch -M main
git remote add origin https://github.com/YOUR_NAME/YOUR_REPO.git
git push -u origin main
```

GitHub asks for a personal access token in place of your password. `Dockerfile`
must be at the top level of the repository. Never commit `.env`.

### 3. Create the service

1. In [Railway](https://railway.com): **New Project → Deploy from GitHub repo**
   and pick the repository. Railway builds it with the `Dockerfile`.
2. **Variables**: add `BOT_TOKEN`, `API_ID`, `API_HASH`, `ASSISTANT_SESSION`,
   `SESSION_START_DELAY_SECONDS=30`,
   `RAILWAY_DEPLOYMENT_DRAINING_SECONDS=15`, and anything else you need from
   [`.env.example`](.env.example). Leave empty settings out.
3. **Settings**: leave Start Command empty (the Dockerfile sets it). Set
   Healthcheck Path to `/health`. Keep **1 replica**, teardown overlap 0, and
   app sleeping (Serverless) off.
4. Deploy. No public domain is needed: the bot uses polling.

The healthcheck only shows that the program is running. It does **not** show
that the assistant connected or that audio works.

### 4. Check it

1. In the deploy logs look for `bot identified`, then (after up to about a
   minute) `assistant connected`.
2. Send `/start` to the bot. The welcome picture should appear.
3. Add the bot to a group as admin (with the right to invite users), start a
   voice chat, and send `/play <song name>`. Listen for sound, then try
   `/pause`, `/resume`, `/skip` and `/stop`.

## Troubleshooting

| Problem | What to do |
|---|---|
| "Sign in to confirm you're not a bot" | YouTube is blocking the server. Set `COOKIES` using a throwaway Google account, or a proxy in `YTDLP_ARGS` |
| `Network is unreachable` for an IPv6 address | Enable Outbound IPv6 in the service's network settings |
| Joins the voice chat but no sound | Check the logs for WebRTC/UDP or ffmpeg errors. Voice needs outbound UDP |
| `AUTH_KEY_DUPLICATED` | The session is running twice. Stop the other copy. You may need a new session string |
| No welcome picture | Open the image URL in a browser; the logs say why it failed |

## Commands

- Everyone: `/start`, `/help`, `/play`, `/queue`, `/playlist`, `/ping`
- Playback controls (limited to admins where the group requires it): `/skip`, `/pause`, `/resume`, `/stop`, `/clear`
- Group admins: `/ban`, `/unban`, `/kick`, `/mute`, `/unmute`, `/tmute`
- Owner: `/broadcast`, `/bstatus`, `/bcancel`, `/live`, `/prime`

## Notes

- **Platform:** linux/amd64 with glibc. It cannot be built natively on Android
  (Termux) or Alpine, or on ARM, with the bundled build steps.
- **NTgCalls** is pinned to v2.2.5, matching the Go bindings in
  `internal/core/vc/ntgcalls`. Do not upgrade one without the other.
- **gogram** moved to a new repository, so `go.mod` has a `replace` line that
  fetches the same v1.7.71 source from there.
- yt-dlp cannot download DRM-protected services such as Spotify, even though
  the help text mentions it. Use a song name or a YouTube link.
- Upgrading an older install whose `MONGO_DB` was unset: the idle timer used a
  database called `kustmusic`. Playlists already used `shadow_music`.

## Development

```bash
go test ./...      # needs Linux and the NTgCalls files the Dockerfile downloads
docker build .
```

## License

See [LICENSE](LICENSE). Its copyright notice must stay with the code.
