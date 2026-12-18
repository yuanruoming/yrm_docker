// Package notify sends problem notifications (Telegram) and decides which Docker
// events are worth one.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// TelegramAPI is the Bot API base URL; tests point it at a local server.
var TelegramAPI = "https://api.telegram.org"

var httpClient = &http.Client{Timeout: 15 * time.Second}

// errRefused: Telegram was reached but did not accept the request.
var errRefused = errors.New("Telegram")

type botReply struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
}

func callBot(ctx context.Context, token, method string, body any) (json.RawMessage, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, errors.New("Enter the bot token first")
	}
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, TelegramAPI+"/bot"+token+"/"+method, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, errors.New("Could not reach Telegram")
	}
	defer resp.Body.Close()
	var reply botReply
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return nil, fmt.Errorf("Telegram answered %s", resp.Status)
	}
	if !reply.OK {
		switch {
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound:
			return nil, errors.New("The bot token is not valid")
		case strings.Contains(reply.Description, "chat not found"):
			return nil, errors.New("Chat not found: send /start to your bot, then Detect again")
		case strings.Contains(reply.Description, "bot was blocked"):
			return nil, errors.New("You blocked the bot in Telegram; unblock it first")
		}
		return nil, fmt.Errorf("%w: %s", errRefused, reply.Description)
	}
	return reply.Result, nil
}

// Send posts a plain-text message to one chat.
func Send(ctx context.Context, token, chatID, text string) error {
	return send(ctx, token, chatID, text, nil)
}

// SendMessage sends a notification, its log as a block of code below the text.
func SendMessage(ctx context.Context, token, chatID string, m Message) error {
	if m.Log == "" {
		return Send(ctx, token, chatID, m.Text())
	}
	head := m.Text() + "\n\n"
	err := send(ctx, token, chatID, head+m.Log, []map[string]any{
		{"type": "pre", "offset": utf16Len(head), "length": utf16Len(m.Log)},
	})
	if errors.Is(err, errRefused) {
		// The problem matters more than its log.
		return Send(ctx, token, chatID, m.Text())
	}
	return err
}

func send(ctx context.Context, token, chatID, text string, entities []map[string]any) error {
	if strings.TrimSpace(chatID) == "" {
		return errors.New("Enter the chat ID first")
	}
	body := map[string]any{
		"chat_id":                  strings.TrimSpace(chatID),
		"text":                     text,
		"disable_web_page_preview": true,
	}
	if entities != nil {
		body["entities"] = entities
	}
	_, err := callBot(ctx, token, "sendMessage", body)
	return err
}

// Chat is who the bot last heard from.
type Chat struct {
	ID   string `json:"chatId"`
	Name string `json:"name"`
}

// DetectChat finds the chat of the latest message sent to the bot (the user's /start),
// so nobody has to look up a numeric chat ID.
func DetectChat(ctx context.Context, token string) (Chat, error) {
	raw, err := callBot(ctx, token, "getUpdates", nil)
	if err != nil {
		return Chat{}, err
	}
	var updates []struct {
		Message *struct {
			Chat struct {
				ID        int64  `json:"id"`
				Title     string `json:"title"`
				FirstName string `json:"first_name"`
				LastName  string `json:"last_name"`
				Username  string `json:"username"`
			} `json:"chat"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &updates); err != nil {
		return Chat{}, errors.New("Unexpected answer from Telegram")
	}
	for i := len(updates) - 1; i >= 0; i-- {
		m := updates[i].Message
		if m == nil {
			continue
		}
		c := m.Chat
		name := strings.TrimSpace(c.FirstName + " " + c.LastName)
		if c.Title != "" {
			name = c.Title
		}
		if name == "" && c.Username != "" {
			name = "@" + c.Username
		}
		return Chat{ID: strconv.FormatInt(c.ID, 10), Name: name}, nil
	}
	bot := "your bot"
	if me, err := callBot(ctx, token, "getMe", nil); err == nil {
		var info struct {
			Username string `json:"username"`
		}
		if json.Unmarshal(me, &info) == nil && info.Username != "" {
			bot = "@" + info.Username
		}
	}
	return Chat{}, fmt.Errorf("%s has no message yet: open %s in Telegram (not @BotFather), press Start, then Detect again", bot, bot)
}
