package link

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeServerStore struct {
	servers []Server
	nextID  int64
	deleted []int64
	saveErr error
}

func (f *fakeServerStore) ListServers(ctx context.Context) ([]Server, error) {
	return append([]Server(nil), f.servers...), nil
}

func (f *fakeServerStore) SaveServer(ctx context.Context, s Server) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	if s.ID == 0 {
		f.nextID++
		s.ID = f.nextID
	}
	for i := range f.servers {
		if f.servers[i].ID == s.ID {
			f.servers[i] = s
			return nil
		}
	}
	f.servers = append(f.servers, s)
	return nil
}

func (f *fakeServerStore) DeleteServer(ctx context.Context, id int64) error {
	f.deleted = append(f.deleted, id)
	for i := range f.servers {
		if f.servers[i].ID == id {
			f.servers = append(f.servers[:i], f.servers[i+1:]...)
			return nil
		}
	}
	return nil
}

func TestServersAddListRemove(t *testing.T) {
	ctx := context.Background()
	store := &fakeServerStore{}
	s, err := Add(ctx, store, "  My Server  ", "  mc.example.com:25566 ")
	if err != nil {
		t.Fatalf("Add error: %v", err)
	}
	if s.Name != "My Server" || s.Addr != "mc.example.com" || s.Port != 25566 {
		t.Fatalf("Add returned %+v", s)
	}
	if len(store.servers) != 1 || store.servers[0].Addr != "mc.example.com" {
		t.Fatalf("store = %+v", store.servers)
	}
	list, err := List(ctx, store)
	if err != nil || len(list) != 1 || list[0].Name != "My Server" {
		t.Fatalf("List = %+v, %v", list, err)
	}
	if err := Remove(ctx, store, 1); err != nil {
		t.Fatalf("Remove error: %v", err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != 1 {
		t.Fatalf("deleted = %v", store.deleted)
	}
	if _, err := Add(ctx, store, "bad", "bad host"); err == nil {
		t.Fatal("Add invalid address should fail")
	}
	if len(store.servers) != 0 {
		t.Fatalf("invalid address should not be saved: %+v", store.servers)
	}
	if err := Remove(ctx, store, 0); err == nil {
		t.Fatal("Remove id=0 should fail")
	}
}

func TestServersErrors(t *testing.T) {
	ctx := context.Background()
	store := &fakeServerStore{saveErr: errors.New("disk full")}
	if _, err := Add(ctx, store, "x", "127.0.0.1"); err == nil {
		t.Fatal("Add should wrap store error")
	}
	if _, err := List(ctx, nil); err == nil {
		t.Fatal("List nil store should fail")
	}
	if err := Remove(ctx, nil, 1); err == nil {
		t.Fatal("Remove nil store should fail")
	}
}

func TestApplyPing(t *testing.T) {
	s := Server{ID: 1, Name: "s"}
	ok := ApplyPing(s, Status{Latency: 150 * time.Millisecond}, nil)
	if ok.LastLatencyMS != 150 || ok.LastErr != "" {
		t.Fatalf("success merge = %+v", ok)
	}
	failed := ApplyPing(ok, Status{}, errors.New("boom"))
	if failed.LastLatencyMS != 150 || failed.LastErr != "boom" {
		t.Fatalf("failure merge = %+v", failed)
	}
}

func TestServersUpdate(t *testing.T) {
	ctx := context.Background()
	store := &fakeServerStore{servers: []Server{{ID: 7, Name: "old", Addr: "mc.example.com", Port: 25565}}, nextID: 7}
	added := store.servers[0]
	got, err := Update(ctx, store, added.ID, "  New Name ", " 127.0.0.1:25570 ")
	if err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if got.ID != added.ID || got.Name != "New Name" || got.Addr != "127.0.0.1" || got.Port != 25570 {
		t.Fatalf("Update returned %+v", got)
	}
	if len(store.servers) != 1 || store.servers[0].Name != "New Name" || store.servers[0].Port != 25570 {
		t.Fatalf("store = %+v", store.servers)
	}
	if got, err := Update(ctx, store, added.ID, "", "mc.example.com:25565"); err != nil || got.Name != "mc.example.com" {
		t.Fatalf("空名称应回落到主机名: %+v, %v", got, err)
	}
	if _, err := Update(ctx, store, added.ID, "x", "bad host"); err == nil {
		t.Fatal("Update invalid address should fail")
	}
	if len(store.servers) != 1 || store.servers[0].Addr != "mc.example.com" {
		t.Fatalf("非法地址不应写入: %+v", store.servers)
	}
	if _, err := Update(ctx, store, 999, "x", "127.0.0.1:25565"); err == nil {
		t.Fatal("Update missing id should fail")
	}
	if _, err := Update(ctx, store, 0, "x", "127.0.0.1:25565"); err == nil {
		t.Fatal("Update id=0 should fail")
	}
	if _, err := Update(ctx, nil, 1, "x", "127.0.0.1:25565"); err == nil {
		t.Fatal("Update nil store should fail")
	}
}
