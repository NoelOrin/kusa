package ui

import (
	"testing"

	"github.com/NoelOrin/kusa/internal/event"
)

func TestSubscribeCountsDroppedEvents(t *testing.T) {
	bus := event.NewBus()
	s := testState(PageLogs)
	unsub := s.Subscribe(bus)
	defer unsub()
	const extra = 17
	for i := 0; i < eventBuffer+extra; i++ {
		bus.Publish(event.TopicLaunchOutput, event.LaunchOutput{Instance: "survival", Line: "line", Seq: uint64(i)})
	}
	if got := s.DroppedEvents(); got != extra {
		t.Fatalf("DroppedEvents = %d, want %d", got, extra)
	}
}
