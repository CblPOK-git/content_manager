package sleep

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCtx(t *testing.T) {
	if err := Ctx(context.Background(), time.Millisecond); err != nil {
		t.Errorf("Ctx: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if err := Ctx(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("Ctx on a cancelled ctx = %v, want context.Canceled", err)
	}
	if time.Since(start) > time.Second {
		t.Error("Ctx waited despite the cancelled ctx")
	}
}
