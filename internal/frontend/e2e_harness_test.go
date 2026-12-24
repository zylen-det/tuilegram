package frontend

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/zylen-det/tuilegram/internal/auth"
	"github.com/zylen-det/tuilegram/internal/config"
	"github.com/zylen-det/tuilegram/internal/domain"
	"github.com/zylen-det/tuilegram/internal/platform"
	"github.com/zylen-det/tuilegram/internal/telegram"
)

type e2eResolver struct {
	broker *auth.Broker
	prompt bool
}

func (r e2eResolver) Resolve(ctx context.Context) (config.Runtime, error) {
	if !r.prompt {
		return config.Runtime{APIID: 12345, APIHash: "test-hash"}, nil
	}
	if _, err := r.broker.Ask(ctx, auth.Prompt{Kind: auth.PromptAPIID, Label: "Telegram API ID"}); err != nil {
		return config.Runtime{}, err
	}
	hash, err := r.broker.Ask(ctx, auth.Prompt{Kind: auth.PromptAPIHash, Label: "Telegram API Hash", Secret: true})
	if err != nil {
		return config.Runtime{}, err
	}
	return config.Runtime{APIID: 12345, APIHash: hash}, nil
}

type e2eApp struct {
	t         *testing.T
	ctx       context.Context
	cancel    context.CancelFunc
	broker    *auth.Broker
	fake      *telegram.Fake
	clipboard *platform.FakeClipboard
	notifier  *platform.FakeNotifier
	handler   *Handler
	model     AppModel
	msgCh     chan tea.Msg
}

type e2eOptions struct {
	promptAuth bool
	width      int
	height     int
}

type e2eOption func(*e2eOptions)

func withPromptAuth() e2eOption {
	return func(o *e2eOptions) { o.promptAuth = true }
}

func withSize(w, h int) e2eOption {
	return func(o *e2eOptions) { o.width = w; o.height = h }
}

func newE2EApp(t *testing.T, data telegram.FakeData, opts ...e2eOption) *e2eApp {
	t.Helper()
	cfg := e2eOptions{width: 120, height: 30}
	for _, opt := range opts {
		opt(&cfg)
	}

	ctx, cancel := context.WithCancel(context.Background())
	broker := auth.NewBroker()
	fake := telegram.NewFake(data)
	clipboard := &platform.FakeClipboard{}
	notifier := &platform.FakeNotifier{}

	handler := NewHandler(
		ctx,
		e2eResolver{broker: broker, prompt: cfg.promptAuth},
		func(config.Runtime, auth.Prompter) (telegram.Client, error) {
			return fake, nil
		},
		broker,
		nil,
		clipboard,
	)
	handler.SetNotifier(notifier)

	model, err := NewAppModel(InitialState(), handler)
	if err != nil {
		t.Fatalf("NewAppModel: %v", err)
	}

	app := &e2eApp{
		t:         t,
		ctx:       ctx,
		cancel:    cancel,
		broker:    broker,
		fake:      fake,
		clipboard: clipboard,
		notifier:  notifier,
		handler:   handler,
		model:     model,
		msgCh:     make(chan tea.Msg, 256),
	}

	t.Cleanup(func() {
		cancel()
		if cmd := handler.Cmd(BeginShutdown{}); cmd != nil {
			_ = cmd()
		}
	})

	app.dispatch(app.model.Init())
	app.send(tea.WindowSizeMsg{Width: cfg.width, Height: cfg.height})
	if !cfg.promptAuth {
		app.waitUntil("chats loaded", func() bool {
			return app.model.Snapshot().ChatsLoaded
		})
		_ = fake.Emit(ctx, telegram.ConnectionChanged{State: domain.ConnectionOnline})
		app.waitUntil("connection online", func() bool {
			return app.model.Snapshot().Connection == domain.ConnectionOnline
		})
	}
	return app
}

func (a *e2eApp) dispatch(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if msg == nil {
			return
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				a.dispatch(sub)
			}
			return
		}
		select {
		case a.msgCh <- msg:
		case <-a.ctx.Done():
		}
	}()
}

func (a *e2eApp) send(msg tea.Msg) {
	next, cmd := a.model.Update(msg)
	a.model = next.(AppModel)
	a.dispatch(cmd)
}

func (a *e2eApp) waitUntil(desc string, cond func() bool) {
	a.t.Helper()
	if cond() {
		return
	}
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for !cond() {
		select {
		case msg := <-a.msgCh:
			a.send(msg)
		case <-deadline.C:
			a.t.Fatalf("timed out waiting for %s\nview:\n%s", desc, a.view())
		}
	}
}

func (a *e2eApp) settle() {
	a.t.Helper()
	idle := time.NewTimer(25 * time.Millisecond)
	defer idle.Stop()
	for {
		select {
		case msg := <-a.msgCh:
			a.send(msg)
			if !idle.Stop() {
				select {
				case <-idle.C:
				default:
				}
			}
			idle.Reset(25 * time.Millisecond)
		case <-idle.C:
			return
		}
	}
}

func (a *e2eApp) view() string {
	return ansi.Strip(a.model.View().Content)
}

func (a *e2eApp) resize(w, h int) {
	a.send(tea.WindowSizeMsg{Width: w, Height: h})
}

func (a *e2eApp) pressKey(r rune, mods ...tea.KeyMod) {
	var mod tea.KeyMod
	for _, m := range mods {
		mod |= m
	}
	text := ""
	if mod == 0 || mod == tea.ModShift {
		text = string(r)
	}
	a.send(tea.KeyPressMsg(tea.Key{Code: r, Text: text, Mod: mod}))
	a.settle()
}

func (a *e2eApp) pressSpecial(code rune, mods ...tea.KeyMod) {
	var mod tea.KeyMod
	for _, m := range mods {
		mod |= m
	}
	a.send(tea.KeyPressMsg(tea.Key{Code: code, Mod: mod}))
	a.settle()
}

func (a *e2eApp) typeText(s string) {
	for _, r := range s {
		a.send(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
	a.settle()
}

func (a *e2eApp) clickAt(pt image.Point) {
	a.send(tea.MouseClickMsg{X: pt.X, Y: pt.Y, Button: tea.MouseLeft})
	a.send(tea.MouseReleaseMsg{X: pt.X, Y: pt.Y, Button: tea.MouseLeft})
	a.settle()
}

func (a *e2eApp) focusPane(target Focus) {
	a.t.Helper()
	for i := 0; i < 4 && a.model.Snapshot().Focus != target; i++ {
		a.pressSpecial(tea.KeyTab, tea.ModShift)
	}
	if a.model.Snapshot().Focus != target {
		a.t.Fatalf("could not focus %v (current=%v)", target, a.model.Snapshot().Focus)
	}
}

func (a *e2eApp) findHitRect(pred func(Hit) bool) (image.Rectangle, bool) {
	_ = a.model.View()
	frame := composeApplication(Select(a.model.Snapshot(), time.Local), time.Local)
	for _, h := range frame.Hits {
		if pred(h) {
			return h.Rect, true
		}
	}
	return image.Rectangle{}, false
}

func sampleE2EData() telegram.FakeData {
	now := time.Date(2026, time.October, 1, 12, 0, 0, 0, time.UTC)
	return telegram.FakeData{
		Users: map[domain.UserID]domain.User{
			10: {ID: 10, Name: "Mina Chen", Username: "minachen", AccentColorID: 1},
			20: {ID: 20, Name: "Iris Park", Username: "irispark", AccentColorID: 2},
			99: {ID: 99, Name: "Self User", Username: "selfuser"},
		},
		Chats: []domain.Chat{
			{
				ID: 1, Kind: domain.ChatPrivate, Title: "Mina Chen", Order: 300,
				LastMessage: "See you at 5", LastMessageAt: now.Unix(), UnreadCount: 2, CanSend: true, CanReact: true,
			},
			{
				ID: 2, Kind: domain.ChatSupergroup, Title: "Terminal Makers", Username: "termmakers", Order: 200,
				LastMessage: "Welcome!", LastMessageAt: now.Add(-time.Minute).Unix(), UnreadMentionCount: 1,
				CanSend: true, CanReact: true,
			},
			{
				ID: 3, Kind: domain.ChatSupergroup, Title: "Forum Hub", IsForum: true, Order: 100,
				LastMessage: "Topic update", LastMessageAt: now.Add(-2 * time.Minute).Unix(), CanSend: true,
			},
		},
		Messages: map[domain.ChatID][]domain.Message{
			1: {
				{
					ID: 101, ChatID: 1, Sender: domain.SenderRef{Kind: domain.SenderUser, ID: 10}, SenderName: "Mina Chen",
					SentAt: now.Add(-2 * time.Minute), Kind: domain.MessageText,
					Text: "Check https://example.com/docs",
					Entities: []domain.TextEntity{
						{Kind: domain.EntityLink, Link: domain.LinkTextURL, Offset: 6, Length: 24, URL: "https://example.com/docs"},
					},
				},
				{
					ID: 102, ChatID: 1, Sender: domain.SenderRef{Kind: domain.SenderUser, ID: 99}, SenderName: "Self User", Outgoing: true,
					SentAt: now.Add(-time.Minute), Kind: domain.MessageText,
					Text: "See you at 5",
				},
			},
			2: {
				{
					ID: 201, ChatID: 2, Sender: domain.SenderRef{Kind: domain.SenderUser, ID: 20}, SenderName: "Iris Park",
					SentAt: now.Add(-3 * time.Minute), Kind: domain.MessageService, Service: true,
					Text: "Iris Park joined the group",
				},
				{
					ID: 202, ChatID: 2, Sender: domain.SenderRef{Kind: domain.SenderUser, ID: 20}, SenderName: "Iris Park",
					SentAt: now.Add(-time.Minute), Kind: domain.MessageText,
					Text: "Welcome!",
				},
			},
			3: {
				{
					ID: 301, ChatID: 3, TopicID: 10, Sender: domain.SenderRef{Kind: domain.SenderUser, ID: 20}, SenderName: "Iris Park",
					SentAt: now.Add(-time.Minute), Kind: domain.MessageText,
					Text: "Topic update",
				},
			},
		},
		MessageProperties: map[telegram.MessageIdentity]domain.MessageCapabilities{
			{ChatID: 1, MessageID: 101}: {Reply: true, Forward: true, Copy: true, Pin: true},
			{ChatID: 1, MessageID: 102}: {Reply: true, Edit: true, DeleteForSelf: true, DeleteForAll: true, Copy: true},
			{ChatID: 2, MessageID: 202}: {Reply: true, Pin: true, Copy: true},
			{ChatID: 3, MessageID: 301}: {Reply: true, Copy: true},
		},
		Members: map[domain.ChatID][]domain.ChatMember{
			2: {
				{User: domain.User{ID: 99, Name: "Self User"}, Role: domain.ChatMemberRoleOwner},
				{User: domain.User{ID: 20, Name: "Iris Park"}, Role: domain.ChatMemberRoleMember},
			},
		},
		Topics: map[domain.ChatID][]domain.ForumTopic{
			3: {
				{ID: 10, ChatID: 3, Name: "General", UnreadCount: 1},
				{ID: 11, ChatID: 3, Name: "Releases"},
			},
		},
		BotCommands: map[domain.ChatID][]domain.BotCommand{
			1: {{Name: "help", Description: "Show help"}},
		},
		Stickers: []domain.StickerRef{
			{Emoji: "👋", File: domain.MediaFileRef{ID: 901, CanDownload: true}},
		},
	}
}

func assertContainsAll(t *testing.T, haystack string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(haystack, n) {
			t.Fatalf("expected view to contain %q\nview:\n%s", n, haystack)
		}
	}
}
