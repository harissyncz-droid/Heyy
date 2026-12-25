package main

import (
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"shadowmusic/internal/telegram"
)

const maxTitleLen = 20

var (
	communityURL    = getenv("COMMUNITY_URL", "")
	supportURL      = getenv("SUPPORT_URL", "")
	supportUsername = getenv("SUPPORT_USERNAME", "")
	updatesURL      = getenv("UPDATES_URL", "")
	addToGroupURL   = ""
)

func toBoldUnicode(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteRune('𝗔' + (r - 'A'))
		case r >= 'a' && r <= 'z':
			b.WriteRune('𝗮' + (r - 'a'))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func actorOf(u *telegram.User) string {
	if u == nil {
		return ""
	}
	return mentionUser(u.ID, u.FirstName)
}

func byActor(actor string) string {
	if actor == "" {
		return ""
	}
	return "\n<i>by</i> " + actor
}

func visibleButtons(kb telegram.InlineKeyboard) telegram.InlineKeyboard {
	var out telegram.InlineKeyboard
	for _, row := range kb {
		var keep []telegram.InlineButton
		for _, b := range row {
			if b.URL != "" || b.CallbackData != "" {
				keep = append(keep, b)
			}
		}
		if len(keep) > 0 {
			out = append(out, keep)
		}
	}
	return out
}

func mentionUser(userID int64, name string) string {
	if name == "" {
		name = "Someone"
	}
	return fmt.Sprintf(`<a href="tg://user?id=%d">%s</a>`, userID, htmlEscape(name))
}

func queueAddedCaption(title, readableDuration, requesterMention string, position int) string {
	return fmt.Sprintf(
		"<b>✨ ᴀᴅᴅᴇᴅ ᴛᴏ ǫᴜᴇᴜᴇ</b>\n\n"+
			"<blockquote>❍ <b>ᴛɪᴛʟє ➥</b> %s\n"+
			"❍ <b>ᴛɪϻє ➥</b> %s\n"+
			"❍ <b>ʙʏ ➥</b> %s</blockquote>\n"+
			"🔢 <b>ǫᴜєᴜє ɴᴜᴍʙєʀ:</b> <code>%d</code>",
		htmlEscape(title), htmlEscape(readableDuration), requesterMention, position,
	)
}

func queueAddedKeyboard() telegram.InlineKeyboard {
	return telegram.InlineKeyboard{
		{
			{Text: "⏭ Skip", CallbackData: "skip", Style: telegram.StylePrimary},
			{Text: "🗑 Clear", CallbackData: "clear", Style: telegram.StyleDanger},
		},
	}
}

// Updated SHADOW MUSIC welcome image.
const welcomeImageURL = "https://i.postimg.cc/Kv11JRbv/7509ab97aae199e6e9ffd9081e0d8165.jpg"

func (a *App) sendHome(chatID int64, caption string, kb telegram.InlineKeyboard) {
	_, err := a.tg.SendPhoto(chatID, welcomeImageURL, caption, kb)
	if err == nil {
		return
	}
	a.log.Warn("welcome picture by URL failed, uploading it instead", "err", err)
	data, err := fetchImage(welcomeImageURL)
	if err == nil {
		_, err = a.tg.SendCachedPhoto(chatID, "welcome", data, caption, kb)
	}
	if err != nil {
		a.log.Warn("welcome picture failed, sending text only", "err", err)
		_, _ = a.tg.SendMessage(chatID, caption, kb)
	}
}

func fetchImage(url string) ([]byte, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		return nil, fmt.Errorf("image URL returned %s (%s)", resp.Status, resp.Header.Get("Content-Type"))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 10<<20 {
		return nil, fmt.Errorf("image is larger than 10 MB")
	}
	return data, nil
}

func shortTitle(title string, n int) string {
	runes := []rune(title)
	if len(runes) <= n {
		return title
	}
	return string(runes[:n-1]) + "…"
}

func assistantMissingCard(missing *assistantMissingError, until time.Time, allLimited bool) (string, telegram.InlineKeyboard) {
	account := missing.Mention()

	var b strings.Builder
	b.WriteString("<b>🎧 ᴄᴏᴜʟᴅɴ'ᴛ ɢᴇᴛ sᴇᴛ ᴜᴘ</b>\n\n")
	if allLimited && !until.IsZero() {
		b.WriteString("Telegram has temporarily rate-limited my voice-chat accounts from joining new groups. " +
			"<b>The limit clears in " + humanizeWait(time.Until(until)) + "</b> — and sending /play again before " +
			"then makes the wait longer, so please don't.\n\n")
	} else {
		b.WriteString("I couldn't walk my voice-chat account into this group. " +
			"This is usually Telegram rate-limiting the account for joining groups, " +
			"and retrying /play tends to make that worse rather than better.\n\n")
	}

	b.WriteString("<b>Fastest fix — add this account to the group yourself:</b>\n")
	b.WriteString("• " + account + "\n")
	b.WriteString("\nAdding it by hand isn't rate-limited, so it works straight away. " +
		"Then tap the button and I'll carry on with your song.")

	return b.String(), visibleButtons(telegram.InlineKeyboard{
		{{Text: "✅ ɪ'ᴠᴇ ᴀᴅᴅᴇᴅ ɪᴛ — ᴄᴀʀʀʏ ᴏɴ", CallbackData: "assistant_added", Style: telegram.StyleSuccess}},
		{{Text: "🛟 Support", URL: supportURL}},
	})
}

func humanizeWait(d time.Duration) string {
	if d <= 0 {
		return "a moment"
	}
	if d < time.Minute {
		secs := int(d.Round(time.Second).Seconds())
		if secs <= 1 {
			return "1 second"
		}
		return fmt.Sprintf("%d seconds", secs)
	}
	mins := int((d + time.Minute - time.Second).Truncate(time.Minute).Minutes())
	if mins <= 1 {
		return "1 minute"
	}
	if mins < 60 {
		return fmt.Sprintf("%d minutes", mins)
	}
	hours := mins / 60
	rem := mins % 60
	if rem == 0 {
		if hours == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", hours)
	}
	return fmt.Sprintf("%dh %dm", hours, rem)
}

func oneLineTitle(title string) string {
	runes := []rune(title)
	if len(runes) <= maxTitleLen {
		return title
	}
	return string(runes[:maxTitleLen-1]) + "…"
}

// Updated stylish SHADOW MUSIC welcome screen.
func buildHomeScreen(userLink string) (string, telegram.InlineKeyboard) {
	caption := fmt.Sprintf(
		"👋 <b>ʜᴇʟʟᴏ,</b> %s<b>!</b>\n\n"+
			"✨ <b>𝗦𝗛𝗔𝗗𝗢𝗪 𝗠𝗨𝗦𝗜𝗖</b> ✨\n"+
			"<i>ʏᴏᴜʀ ɢʀᴏᴜᴘ's ᴘᴇʀsᴏɴᴀʟ ᴅᴊ</i>\n\n"+
			"<blockquote>🎵 <b>ᴘʀᴇᴍɪᴜᴍ ᴀᴜᴅɪᴏ</b>\n"+
			"│ 🚀 𝟸𝟺/𝟽 ɴᴏɴ-sᴛᴏᴘ ᴘʟᴀʏʙᴀᴄᴋ\n"+
			"│ 🔊 ʜɪɢʜ-ғɪᴅᴇʟɪᴛʏ, ɴᴏ ʟᴀɢ\n"+
			"│ 📀 ʏᴏᴜᴛᴜʙᴇ · sᴘᴏᴛɪғʏ · ᴀᴘᴘʟᴇ · ʀᴇssᴏ\n"+
			"│ 🤖 sᴍᴀʀᴛ ᴀᴜᴛᴏ-ǫᴜᴇᴜᴇ</blockquote>\n"+
			"<blockquote expandable>🛡 <b>ɢʀᴏᴜᴘ ᴛᴏᴏʟs</b>\n"+
			"│ 🛠 ʙᴀɴ, ᴋɪᴄᴋ, ᴍᴜᴛᴇ, ᴘᴀᴜsᴇ, sᴋɪᴘ\n"+
			"│ ✨ ᴘᴇʀsᴏɴᴀʟ ᴘʟᴀʏʟɪsᴛs\n"+
			"│ 🎚 sᴍᴀʀᴛ sᴇʀᴠᴇʀ ʟᴏᴀᴅ ʙᴀʟᴀɴᴄɪɴɢ</blockquote>\n\n"+
			"🤫 <tg-spoiler>💡 ᴛɪᴘ: ᴛʀʏ /play ғᴏʟʟᴏᴡᴇᴅ ʙʏ ᴀ sᴏɴɢ ɴᴀᴍᴇ</tg-spoiler>\n"+
			"👇 <i>ᴛᴀᴘ ᴀ ʙᴜᴛᴛᴏɴ ᴛᴏ sᴛᴀʀᴛ ʟɪsᴛᴇɴɪɴɢ!</i>",
		userLink,
	)

	kb := telegram.InlineKeyboard{
		{{Text: "➕ " + toBoldUnicode("Add Me To Your Group"), URL: addToGroupURL, Style: telegram.StyleSuccess}},
		{
			{Text: "❓ " + toBoldUnicode("Commands & Help"), CallbackData: "show_help", Style: telegram.StylePrimary},
			{Text: "💬 " + toBoldUnicode("Community"), URL: communityURL},
		},
		{
			{Text: "🛟 " + toBoldUnicode("Support"), URL: supportURL},
			{Text: "📢 " + toBoldUnicode("Updates"), URL: updatesURL},
		},
	}
	return caption, visibleButtons(kb)
}

func randomTip() string {
	if rand.Float64() > 0.4 {
		return ""
	}
	tips := []string{
		"💡 Tip: use /playlist to manage your saved songs — replay them anytime, no re-searching.",
		"💡 Tip: hit ✨ while a song's playing to save it to your personal /playlist.",
		"💡 Tip: admins can /skip, /pause, /resume, or /stop anytime, no need to wait.",
		"💡 Tip: queueing up several songs at once cuts processing time a lot — try a playlist link.",
		"💡 Tip: I automatically pick whichever server has the least load right now.",
	}
	if supportUsername != "" {
		tips = append(tips, "💡 Tip: stuck or something broke? Contact support at "+supportUsername+".")
	}
	return tips[rand.Intn(len(tips))]
}

const processingSnowflake = "❄️"

const processingStatus = "<blockquote><b>✨ Hold on…</b>\n" +
	"Your track is getting tuned, polished, and sent to the stage! 🥀\n" +
	"💕 <i>Streaming will start in just a moment…</i></blockquote>"

const processingStatusPremium = "<blockquote>✨ <b>ᴘʀᴇᴍɪᴜᴍ ᴅᴇᴛᴇᴄᴛᴇᴅ:</b> <b>ꜱᴘᴇᴇᴅ 𝟻x! 🚀</b>\n" +
	"<i>ᴘʟᴇᴀꜱᴇ ᴡᴀɪᴛ ᴀ ꜰᴇᴡ sᴇᴄᴏɴᴅs…</i></blockquote>"

const queueEndedText = "<blockquote><b>✅ ǫᴜᴇᴜᴇ ᴇɴᴅᴇᴅ</b></blockquote>\n\n" +
	"That was the last track — I've left the voice chat.\n\n" +
	"🎵 Start again any time with <code>/play &lt;song name&gt;</code>"

func queueEndedKeyboard() telegram.InlineKeyboard {
	return visibleButtons(telegram.InlineKeyboard{
		{{Text: "✨ ᴏᴘᴇɴ ᴘʟᴀʏʟɪsᴛ ✨", CallbackData: "playlist_page|0", Style: telegram.StyleSuccess}},
		{
			{Text: "💬 Community", URL: communityURL},
			{Text: "🛟 Support", URL: supportURL},
		},
	})
}

func playerCaption(title, requesterMention, displayServer, modeText string) string {
	caption := "<blockquote><b>🎧 sʜᴀᴅᴏᴡ ✘ ᴍᴜsɪᴄ</b> ⏤͟͞● <i>ɴᴏᴡ sᴛʀєᴀᴍɪɴɢ</i></blockquote>\n" +
		"🎶 <b>" + htmlEscape(shortTitle(title, 42)) + "</b>\n\n" +
		"<blockquote>❍ <b>ʀᴇǫᴜᴇsᴛᴇᴅ ʙʏ:</b> " + requesterMention + "\n" +
		"❍ <b>ʟᴅs sᴇʀᴠᴇʀ:</b> " + htmlEscape(displayServer) + "\n" +
		"❍ <b>ᴍᴏᴅᴇ:</b> " + htmlEscape(modeText) +
		"</blockquote>"

	if tip := randomTip(); tip != "" {
		caption += "\n\n<i>" + htmlEscape(tip) + "</i>"
	}
	return caption
}

func progressBarStyled(elapsed, total float64) string {
	const barLength = 14
	if total <= 0 {
		return "Progress: N/A"
	}
	fraction := elapsed / total
	if fraction > 1 {
		fraction = 1
	}
	markerIndex := int(fraction * barLength)
	if markerIndex >= barLength {
		markerIndex = barLength - 1
	}
	bar := strings.Repeat("━", markerIndex) + "❄️" + strings.Repeat("─", barLength-markerIndex-1)
	return fmt.Sprintf("%s %s %s", formatTime(elapsed), bar, formatTime(total))
}

var iso8601Pattern = regexp.MustCompile(`PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?`)

func iso8601ToSeconds(d string) float64 {
	m := iso8601Pattern.FindStringSubmatch(d)
	if m == nil {
		return 0
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	s, _ := strconv.Atoi(m[3])
	return float64(h*3600 + min*60 + s)
}

func formatTime(seconds float64) string {
	secs := int(seconds)
	m, s := secs/60, secs%60
	h, m := m/60, m%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func playerKeyboard(totalDurationSeconds float64) telegram.InlineKeyboard {
	return playerKeyboardAt(0, totalDurationSeconds)
}

func playerKeyboardAt(elapsed, total float64) telegram.InlineKeyboard {
	return telegram.InlineKeyboard{
		{
			{Text: "▷", CallbackData: "pause"},
			{Text: "II", CallbackData: "resume"},
			{Text: "‣‣I", CallbackData: "skip", Style: telegram.StylePrimary},
			{Text: "▢", CallbackData: "stop", Style: telegram.StyleDanger},
		},
		{{Text: progressBarStyled(elapsed, total), CallbackData: "progress"}},
		{{Text: "✨ ᴀᴅᴅ тσ ρℓαυℓιѕт ✨", CallbackData: "add_to_playlist", Style: telegram.StyleSuccess}},
	}
}
