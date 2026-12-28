package screenshot

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRequestOffline(t *testing.T) {
	s := New()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := s.Request(ctx, "missing")
	if !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
}

func TestPushAndGet(t *testing.T) {
	s := New()
	shot := s.Push("pc", "printscreen", []byte("\x89PNG\r\n\x1a\nfake"))
	got, ok := s.Get(shot.ID)
	if !ok || got.Machine != "pc" || got.Source != "printscreen" {
		t.Fatalf("%+v %v", got, ok)
	}
	if len(s.List()) != 1 || s.List()[0].PNG != nil {
		t.Fatal("list should hide png bytes")
	}
}
