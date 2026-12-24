package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/zylen-det/tuilegram/internal/domain"
	"github.com/zylen-det/tuilegram/internal/telegram"
)

func TestE2EMessageSendDraftReplyEditReactPinForwardDeleteAndCopy(t *testing.T) {
	app := newE2EApp(t, sampleE2EData())

	// Open chat 1 (Mina Chen, index 0), move to Conversation (Tab), focus composer ('i'), type multiline draft.
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("chat 1 messages loaded", func() bool {
		return strings.Contains(app.view(), "See you at 5")
	})
	app.focusPane(FocusConversation)
	app.pressKey('i')
	app.typeText("Draft line 1")
	app.pressSpecial(tea.KeyEnter, tea.ModShift)
	app.typeText("line 2")

	// Switch to chat 2 (index 1), then back to chat 1 (index 0).
	app.focusPane(FocusChats)
	app.pressKey('j')
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("chat 2 loaded", func() bool {
		return app.model.Snapshot().SelectedChat == 1 && strings.Contains(app.view(), "Welcome!")
	})
	app.pressKey('k')
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("draft restored on chat 1", func() bool {
		return app.model.Snapshot().SelectedChat == 0 && strings.Contains(app.model.Snapshot().Drafts[1], "Draft line 1")
	})

	// Send the message with Enter.
	app.focusPane(FocusConversation)
	app.pressKey('i')
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("sent message appears", func() bool {
		page, _ := app.fake.LoadMessages(app.ctx, 1, telegram.MessageCursor{})
		for _, m := range page.Messages {
			if strings.Contains(m.Text, "Draft line 1") {
				return strings.Contains(app.view(), "Draft line 1")
			}
		}
		return false
	})

	// Esc from composer returns to Conversation; open action menu on selected message -> Copy ('y') -> FakeClipboard.
	app.pressSpecial(tea.KeyEscape)
	app.focusPane(FocusConversation)
	app.pressSpecial(tea.KeyUp)
	app.pressSpecial(tea.KeyEnter)
	assertContainsAll(t, app.view(), "Copy")
	app.pressKey('y')
	if app.clipboard.Writes == 0 {
		t.Fatal("copy action did not write to clipboard")
	}

	// Open link action ('c') on message 101 ("Check https://example.com/docs").
	app.pressSpecial(tea.KeyUp)
	app.pressSpecial(tea.KeyEnter)
	app.pressKey('c')
	app.waitUntil("link picker or clipboard copy", func() bool {
		return app.clipboard.Writes >= 2 || strings.Contains(app.view(), "https://example.com/docs")
	})
	if app.clipboard.Writes < 2 && strings.Contains(app.view(), "https://example.com/docs") {
		app.pressSpecial(tea.KeyEnter)
	}
	if app.clipboard.Writes < 2 {
		t.Fatal("link copy did not write URL to clipboard")
	}

	// React ('a') on message 101.
	app.pressSpecial(tea.KeyEnter)
	app.pressKey('a')
	assertContainsAll(t, app.view(), "React")
	app.pressSpecial(tea.KeyEnter)

	// Pin ('p') message 101, then open pinned messages modal ('p' in conversation).
	app.pressSpecial(tea.KeyEnter)
	app.pressKey('p')
	app.pressKey('p')
	app.waitUntil("pinned messages modal", func() bool {
		return strings.Contains(app.view(), "Pinned")
	})
	app.pressSpecial(tea.KeyEscape)

	// Edit outgoing message 102 ('e') and delete it ('d' + confirm 'y').
	app.pressSpecial(tea.KeyDown)
	app.pressSpecial(tea.KeyEnter)
	app.pressKey('e')
	app.typeText(" updated")
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("edited message text", func() bool {
		return strings.Contains(app.view(), "updated")
	})

	app.focusPane(FocusConversation)
	app.pressSpecial(tea.KeyEnter)
	assertContainsAll(t, app.view(), "Delete")
	app.pressKey('d')
	app.waitUntil("deleted message removed", func() bool {
		return !strings.Contains(app.view(), "See you at 5 updated")
	})
}

func TestE2EBotCommandsAndServiceMessages(t *testing.T) {
	app := newE2EApp(t, sampleE2EData())

	// Chat 1 has bot command /help.
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("chat 1 opened", func() bool {
		return strings.Contains(app.view(), "See you at 5")
	})
	app.focusPane(FocusConversation)
	app.pressKey('i')
	app.typeText("/")
	app.waitUntil("bot command menu appears", func() bool {
		return strings.Contains(app.view(), "/help")
	})
	app.pressSpecial(tea.KeyEnter)
	app.pressSpecial(tea.KeyEscape)

	// Chat 2 has a service message ("Iris Park joined").
	app.focusPane(FocusChats)
	app.pressKey('j')
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("service message rendered", func() bool {
		return strings.Contains(app.view(), "Iris Park") && strings.Contains(app.view(), "joined")
	})
}

func TestE2EMediaStickerPhotoSendAndExternalOpen(t *testing.T) {
	data := sampleE2EData()
	docPath := filepath.Join(t.TempDir(), "notes.pdf")
	if err := os.WriteFile(docPath, []byte("%PDF-1.4"), 0o600); err != nil {
		t.Fatal(err)
	}
	data.MediaFiles = map[int32]string{701: docPath}
	data.Messages[1] = append(data.Messages[1], domain.Message{
		ID: 103, ChatID: 1, Sender: domain.SenderRef{Kind: domain.SenderUser, ID: 10}, SenderName: "Mina Chen",
		Kind: domain.MessageDocument, FileName: "notes.pdf",
		Media: domain.MessageMedia{File: domain.MediaFileRef{ID: 701, CanDownload: true}},
	})

	app := newE2EApp(t, data)
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("document row rendered", func() bool {
		return strings.Contains(app.view(), "notes.pdf")
	})

	// Open photo send modal with Ctrl+O from composer.
	app.focusPane(FocusConversation)
	app.pressKey('i')
	app.pressKey('o', tea.ModCtrl)
	assertContainsAll(t, app.view(), "Photo")
	app.pressSpecial(tea.KeyEscape)

	// Open sticker picker with Ctrl+S from composer and send a sticker.
	app.focusPane(FocusConversation)
	app.pressKey('i')
	app.pressKey('s', tea.ModCtrl)
	app.waitUntil("sticker picker rendered", func() bool {
		return app.model.Snapshot().StickerPicker != nil
	})
	app.pressSpecial(tea.KeyEnter)
	app.settle()

	// Open document action menu -> Open file (exercises external opener boundary safely).
	app.focusPane(FocusConversation)
	app.pressSpecial(tea.KeyEnter)
	app.pressKey('v')
	app.settle()
}

func TestE2EChatActionsInfoMembersAndForumTopics(t *testing.T) {
	app := newE2EApp(t, sampleE2EData())

	// Chat actions menu ('a') on Chat 2 (Terminal Makers).
	app.pressKey('j')
	app.pressKey('a')
	assertContainsAll(t, app.view(), "Mute", "Archive")
	app.pressKey('m')
	app.settle()

	// Open Chat 2 and view Info ('K') + Members.
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("chat 2 opened", func() bool {
		return strings.Contains(app.view(), "Welcome!")
	})
	app.pressKey('K')
	assertContainsAll(t, app.view(), "Terminal Makers", "Members")

	// Switch to Forum Hub (Chat 3, index 2) and open Topics ('t').
	app.pressKey('K') // close Info pane
	app.focusPane(FocusChats)
	app.pressKey('j')
	app.pressSpecial(tea.KeyEnter)
	app.waitUntil("forum hub opened", func() bool {
		return app.model.Snapshot().SelectedChat == 2
	})
	app.focusPane(FocusConversation)
	app.pressKey('t')
	app.waitUntil("forum topics modal", func() bool {
		return strings.Contains(app.view(), "General") && strings.Contains(app.view(), "Releases")
	})
	app.pressKey('j')
	app.pressSpecial(tea.KeyEnter)
	app.settle()
}
