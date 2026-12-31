package lingo

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zhouhao4221/lingo/internal/gitea"
)

func newBotLingo(t *testing.T, h http.HandlerFunc) *Lingo {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	g, err := gitea.New(gitea.Options{BaseURL: srv.URL, Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	return &Lingo{gitea: g, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// 获取失败：等到失败即返回空串；一分钟内再等不会重新请求，也不会等待。
func TestWaitBotLoginFailureDoesNotSpin(t *testing.T) {
	var calls atomic.Int32
	l := newBotLingo(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "{}", http.StatusForbidden)
	})
	if bot := l.waitBotLogin(context.Background()); bot != "" {
		t.Fatalf("bot = %q", bot)
	}
	n, start := calls.Load(), time.Now()
	for range 100 {
		if bot := l.waitBotLogin(context.Background()); bot != "" {
			t.Fatalf("bot = %q", bot)
		}
	}
	if calls.Load() != n || time.Since(start) > time.Second {
		t.Errorf("requests %d -> %d in %v", n, calls.Load(), time.Since(start))
	}
}

// 等待期间连接更换：旧获取作废，改等新连接的获取；ctx 取消时立即返回。
func TestWaitBotLoginResetAndCancel(t *testing.T) {
	var calls atomic.Int32
	first, release := make(chan struct{}), make(chan struct{})
	l := newBotLingo(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			close(first)
			<-release // 旧连接一直没有应答
			return
		}
		_, _ = w.Write([]byte(`{"id":1,"login":"new-bot"}`))
	})
	t.Cleanup(func() { close(release) }) // 先于测试服务关闭
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if bot := l.waitBotLogin(ctx); bot != "" || time.Since(start) > 3*time.Second {
		t.Fatalf("canceled wait = %q after %v", bot, time.Since(start))
	}
	<-first
	got := make(chan string, 1)
	go func() { got <- l.waitBotLogin(context.Background()) }()
	time.Sleep(50 * time.Millisecond)
	l.resetBot()
	select {
	case bot := <-got:
		if bot != "new-bot" {
			t.Errorf("bot = %q", bot)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("waiter not woken by reset")
	}
}
