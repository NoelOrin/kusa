package event

import (
	"sync"
	"testing"
)

func TestPublishReachesSubscribersInOrder(t *testing.T) {
	bus := NewBus()
	var got []int

	bus.Subscribe("progress", func(any) { got = append(got, 1) })
	bus.Subscribe("progress", func(any) { got = append(got, 2) })

	bus.Publish("progress", nil)

	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("got %v, want [1 2]", got)
	}
}

func TestPublishIgnoresOtherTopics(t *testing.T) {
	bus := NewBus()
	called := false

	bus.Subscribe("a", func(any) { called = true })
	bus.Publish("b", nil)

	if called {
		t.Fatal("其他 topic 的订阅者不应被调用")
	}
}

func TestUnsubscribeStopsDelivery(t *testing.T) {
	bus := NewBus()
	count := 0

	unsub := bus.Subscribe("x", func(any) { count++ })
	bus.Publish("x", nil)
	unsub()
	bus.Publish("x", nil)

	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
}

func TestUnsubscribeIsIdempotent(t *testing.T) {
	bus := NewBus()

	unsub := bus.Subscribe("x", func(any) {})
	unsub()
	unsub() // 不应 panic
}

func TestUnsubscribeOneKeepsOther(t *testing.T) {
	bus := NewBus()
	var got []string

	first := bus.Subscribe("x", func(any) { got = append(got, "first") })
	bus.Subscribe("x", func(any) { got = append(got, "second") })

	first()
	bus.Publish("x", nil)

	if len(got) != 1 || got[0] != "second" {
		t.Fatalf("got %v, want [second]", got)
	}
}

func TestPublishUsesSnapshot(t *testing.T) {
	bus := NewBus()
	var gotten int

	bus.Subscribe("x", func(any) { gotten++ })
	bus.Subscribe("x", func(any) {
		bus.Subscribe("x", func(any) { gotten++ })
	})

	bus.Publish("x", nil)

	// 快照里只有最初的两个订阅者：第一个计数，第二个只注册新订阅。
	if gotten != 1 {
		t.Fatalf("gotten = %d, want 1（回调里新增的订阅不应参与本次投递）", gotten)
	}

	// 下一次投递才会看到新增的那个订阅。
	bus.Publish("x", nil)
	if gotten < 3 {
		t.Fatalf("gotten = %d, want >= 3", gotten)
	}
}

func TestConcurrentSubscribeAndPublish(t *testing.T) {
	bus := NewBus()
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unsub := bus.Subscribe("x", func(any) {})
			bus.Publish("x", nil)
			unsub()
		}()
	}
	wg.Wait()
}
