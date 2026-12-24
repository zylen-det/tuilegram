package frontend

import (
	"image"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/zylen-det/tuilegram/internal/domain"
	"github.com/zylen-det/tuilegram/internal/telegram"
)

func TestE2EAuthorizationPromptsMaskSecretsAndUnlockApp(t *testing.T) {
	app := newE2EApp(t, sampleE2EData(), withPromptAuth())

	app.waitUntil("API ID prompt", func() bool {
		return strings.Contains(app.view(), "Telegram API ID")
	})
	app.typeText("12345")
	assertContainsAll(t, app.view(), "12345")
	app.pressSpecial(tea.KeyEnter)

	app.waitUntil("API Hash prompt", func() bool {
		return strings.Contains(app.view(), "Telegram API Hash")
	})
	app.typeText("super-secret-hash")
	if strings.Contains(app.view(), "super-secret-hash") {
		t.Fatal("secret API hash was exposed in rendered view")
	}
	app.pressSpecial(tea.KeyEnter)

	app.waitUntil("chats unlocked", func() bool {
		v := app.view()
		return strings.Contains(v, "Mina Chen") && strings.Contains(v, "Terminal Makers")
	})
}

func TestE2EResponsiveLayoutsAndQuitControls(t *testing.T) {
	app := newE2EApp(t, sampleE2EData(), withSize(140, 30))

	// Open a chat and toggle Info in wide mode (140x30).
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("conversation loaded", func() bool {
		return strings.Contains(app.view(), "See you at 5")
	})
	app.pressKey('K')
	assertContainsAll(t, app.view(), "Mina Chen", "Info")

	// Normal mode (100x24) shows chats + conversation once Info is closed.
	app.pressKey('K')
	app.resize(100, 24)
	assertContainsAll(t, app.view(), "Chats", "See you at 5", "[Send]")

	// Narrow mode (70x22) uses single-page layout.
	app.resize(70, 22)
	assertContainsAll(t, app.view(), "See you at 5")

	// Too small (<60x18) asks for more room while preserving state.
	app.resize(50, 14)
	assertContainsAll(t, app.view(), "60", "18")

	// Restoring size preserves the open conversation.
	app.resize(120, 30)
	assertContainsAll(t, app.view(), "Mina Chen", "See you at 5")

	// Plain 'q' outside modals never quits the application.
	app.pressKey('q')
	if app.model.Snapshot().Quitting {
		t.Fatal("plain 'q' triggered quit")
	}

	// Ctrl+C quits cleanly.
	app.pressKey('c', tea.ModCtrl)
	if !app.model.Snapshot().Quitting {
		t.Fatal("Ctrl+C did not initiate quit")
	}
}

func TestE2EChatListNavigationSearchUnreadAndMouse(t *testing.T) {
	app := newE2EApp(t, sampleE2EData())

	// Jump to mentioned ('m') chat (index 1: Terminal Makers) and open it.
	app.pressKey('m')
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("mentioned chat opened", func() bool {
		return app.model.Snapshot().SelectedChat == 1 && strings.Contains(app.view(), "Welcome!")
	})

	// In Chats focus, '/' opens global chat search.
	app.pressKey('/')
	assertContainsAll(t, app.view(), "Search")
	app.typeText("Forum")
	app.waitUntil("search results rendered", func() bool {
		return strings.Contains(app.view(), "Forum Hub")
	})
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("forum chat opened from search", func() bool {
		return app.model.Snapshot().SelectedChat == 2 && app.model.Snapshot().ChatSearch == nil
	})

	// Mouse: single click focuses a chat row; double-click opens it.
	rect, ok := app.findHitRect(func(h Hit) bool {
		return h.Click.Action == FocusChat && h.Click.ChatID == 1
	})
	if !ok {
		t.Fatal("chat 1 hit target not found")
	}
	pt := image.Pt(rect.Min.X+2, rect.Min.Y)
	app.clickAt(pt)
	app.clickAt(pt)
	app.waitUntil("double-clicked chat 1 opened", func() bool {
		return strings.Contains(app.view(), "Check https://example.com/docs")
	})
}

func TestE2EConnectionAndNotificationFlows(t *testing.T) {
	app := newE2EApp(t, sampleE2EData())

	// Simulate offline -> online transition; active view remains intact.
	_ = app.fake.Emit(app.ctx, telegram.ConnectionChanged{State: domain.ConnectionOffline})
	app.waitUntil("offline state shown", func() bool {
		return app.model.Snapshot().Connection == domain.ConnectionOffline
	})
	_ = app.fake.Emit(app.ctx, telegram.ConnectionChanged{State: domain.ConnectionOnline})
	app.waitUntil("online state restored", func() bool {
		return app.model.Snapshot().Connection == domain.ConnectionOnline
	})

	// Unfocused terminal receives an incoming message -> desktop notification.
	app.send(tea.BlurMsg{})
	_ = app.fake.Emit(app.ctx, telegram.MessageUpserted{
		Message: domain.Message{
			ID: 999, ChatID: 1, Sender: domain.SenderRef{Kind: domain.SenderUser, ID: 10}, SenderName: "Mina Chen",
			Kind: domain.MessageText, Text: "Ping!",
		},
	})
	app.waitUntil("incoming message and notification", func() bool {
		return strings.Contains(app.view(), "Mina Chen") && app.notifier.Notifies > 0
	})
}
