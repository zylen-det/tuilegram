package frontend

import (
	"context"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/zylen-det/tuilegram/internal/auth"
	"github.com/zylen-det/tuilegram/internal/config"
	"github.com/zylen-det/tuilegram/internal/domain"
	"github.com/zylen-det/tuilegram/internal/telegram"
)

func benchmarkState(width, height int) State {
	state := InitialState()
	state.Width = width
	state.Height = height
	state.Layout = layoutForSize(width, height)
	state.Connection = domain.ConnectionOnline
	state.ChatsLoaded = true
	state.Focus = FocusChats

	baseTime := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	const chatCount = 100
	chats := make([]domain.Chat, chatCount)
	for i := range chats {
		id := domain.ChatID(i + 1)
		chats[i] = domain.Chat{
			ID:            id,
			Kind:          domain.ChatBasicGroup,
			Title:         fmt.Sprintf("Synthetic Chat %03d", i+1),
			LastMessage:   fmt.Sprintf("Latest preview line for synthetic chat %d", i+1),
			LastMessageAt: baseTime.Add(time.Duration(i) * time.Minute).Unix(),
			UnreadCount:   i % 5,
			IsPinned:      i < 3,
			CanSend:       true,
			CanReact:      true,
			Order:         int64(chatCount - i),
		}
	}
	state.Chats = chats
	state.SelectedChat = 0
	state.FocusedChat = 0
	state.SelectedMessageChat = chats[0].ID

	const msgCount = 200
	msgs := make([]domain.Message, msgCount)
	for i := range msgs {
		senderID := int64(100 + (i % 6))
		msg := domain.Message{
			ID:         domain.MessageID(i + 1),
			ChatID:     chats[0].ID,
			Sender:     domain.SenderRef{Kind: domain.SenderUser, ID: senderID},
			SenderName: fmt.Sprintf("Member %d", i%6+1),
			SentAt:     baseTime.Add(time.Duration(i) * 45 * time.Second),
			Kind:       domain.MessageText,
			Text: fmt.Sprintf(
				"Synthetic message #%d with enough text to wrap across multiple lines in narrow and normal viewports, plus a link https://example.com/%d.",
				i+1, i+1,
			),
			Entities: []domain.TextEntity{
				{Offset: 10, Length: 7, Kind: domain.EntityBold},
			},
			Reactions: []domain.MessageReaction{
				{Emoji: "👍", Count: (i % 3) + 1, Chosen: i%4 == 0},
			},
		}
		if i > 0 && i%7 == 0 {
			msg.HasReply = true
			msg.ReplyToMessageID = domain.MessageID(i)
		}
		msgs[i] = msg
	}
	state.Messages[chats[0].ID] = msgs
	state.SelectedMessage = domain.MessageID(msgCount)
	state.History[chats[0].ID] = HistoryState{
		Done:            true,
		FollowSelection: true,
	}

	return state
}

func BenchmarkRenderFrame(b *testing.B) {
	sizes := []struct {
		name   string
		width  int
		height int
	}{
		{name: "160x45", width: 160, height: 45},
		{name: "80x24", width: 80, height: 24},
	}

	for _, sz := range sizes {
		b.Run(sz.name, func(b *testing.B) {
			state := benchmarkState(sz.width, sz.height)
			views := editorViews{
				Composer: "Draft message",
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				vm := Select(state, time.UTC)
				frame := composeApplication(vm, time.UTC, views)
				if frame.Content == "" {
					b.Fatal("empty frame")
				}
			}
		})
	}
}

func TestViewDoesNotMutateHitStateAndIgnoresMouseMotion(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	broker := auth.NewBroker()
	fake := telegram.NewFake(telegram.FakeData{})
	handler := NewHandler(
		ctx,
		e2eResolver{broker: broker},
		func(config.Runtime, auth.Prompter) (telegram.Client, error) { return fake, nil },
		broker,
		nil,
		nil,
	)

	model, err := NewAppModel(benchmarkState(120, 30), handler)
	if err != nil {
		t.Fatalf("NewAppModel: %v", err)
	}
	model.invalidateHitRegions()

	view := model.View()
	if view.Content == "" {
		t.Fatal("expected non-empty view content")
	}
	if !model.surface.dirty {
		t.Fatal("View() mutated surface.dirty")
	}

	next, cmd := model.Update(tea.MouseMotionMsg{X: 10, Y: 5})
	if cmd != nil {
		t.Fatal("expected MouseMotionMsg to return nil cmd")
	}
	if _, ok := next.(AppModel); !ok {
		t.Fatalf("unexpected model type %T", next)
	}
}
