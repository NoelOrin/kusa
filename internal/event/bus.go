// Package event 提供进程内的事件总线。
//
// 用于把「安装进度」「启动状态」这类跨包通知解耦：发布方不知道订阅方，
// 订阅方按事件类型注册。总线保证订阅时的快照不被并发修改影响。
package event

import "sync"

// Bus 是进程内事件总线。零值不可用，请用 NewBus。
type Bus struct {
	mu       sync.RWMutex
	nextID   uint64
	handlers map[string][]subscription
}

type subscription struct {
	id      uint64
	handler func(any)
}

// NewBus 创建一个空总线。
func NewBus() *Bus {
	return &Bus{handlers: make(map[string][]subscription)}
}

// Subscribe 注册 handler，返回取消订阅函数。重复调用取消函数是安全的。
//
// Go 的函数值不可比较，因此订阅身份由内部自增 id 标识，
// 而不是靠比较 handler 指针。
func (b *Bus) Subscribe(topic string, handler func(any)) (unsubscribe func()) {
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	b.handlers[topic] = append(b.handlers[topic], subscription{id: id, handler: handler})
	b.mu.Unlock()

	return func() { b.remove(topic, id) }
}

// Publish 把 payload 同步投递给该 topic 当前的全部订阅者。
//
// 投递使用快照：handler 在回调里订阅或退订不影响本次投递。
func (b *Bus) Publish(topic string, payload any) {
	b.mu.RLock()
	current := b.handlers[topic]
	handlers := make([]func(any), len(current))
	for i, s := range current {
		handlers[i] = s.handler
	}
	b.mu.RUnlock()

	for _, h := range handlers {
		h(payload)
	}
}

func (b *Bus) remove(topic string, id uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()

	current := b.handlers[topic]
	rest := make([]subscription, 0, len(current))
	for _, s := range current {
		if s.id != id {
			rest = append(rest, s)
		}
	}
	if len(rest) == 0 {
		delete(b.handlers, topic)
		return
	}
	b.handlers[topic] = rest
}
