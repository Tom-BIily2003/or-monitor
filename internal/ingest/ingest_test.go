package ingest

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestServerReceivesAllowed(t *testing.T) {
	s, err := New("127.0.0.1:0", []string{"127.0.0.0/8"}, 1<<20, 100)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	time.Sleep(20 * time.Millisecond)

	conn, err := net.Dial("udp", s.LocalAddr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Write([]byte("hello"))

	select {
	case p := <-s.Out():
		if string(p.Data) != "hello" {
			t.Fatalf("got %q", p.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting packet")
	}
}

func TestQueueFullDrops(t *testing.T) {
	// maxCount=1、不消费，第二个包应被丢弃计数
	s, err := New("127.0.0.1:0", []string{"127.0.0.0/8"}, 1<<20, 1)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	time.Sleep(20 * time.Millisecond)
	conn, _ := net.Dial("udp", s.LocalAddr())
	defer conn.Close()
	for i := 0; i < 5; i++ {
		conn.Write([]byte("x"))
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if s.Dropped() == 0 {
		t.Fatal("expected some drops")
	}
}
