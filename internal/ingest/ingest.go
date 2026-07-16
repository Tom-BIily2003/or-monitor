package ingest

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"sync/atomic"
)

type Packet struct {
	Data []byte
}

type Server struct {
	conn     *net.UDPConn
	allow    []netip.Prefix
	out      chan Packet
	maxBytes int
	curBytes atomic.Int64
	dropped  atomic.Int64
}

func New(addr string, sourceAllow []string, maxBytes, maxCount int) (*Server, error) {
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadBuffer(8 << 20) // SO_RCVBUF 8MB（受宿主 net.core.rmem_max 限制）
	var prefixes []netip.Prefix
	for _, c := range sourceAllow {
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return nil, fmt.Errorf("bad source_allow cidr %q: %w", c, err)
		}
		prefixes = append(prefixes, p)
	}
	return &Server{
		conn:     conn,
		allow:    prefixes,
		out:      make(chan Packet, maxCount),
		maxBytes: maxBytes,
	}, nil
}

func (s *Server) LocalAddr() string  { return s.conn.LocalAddr().String() }
func (s *Server) Out() <-chan Packet { return s.out }
func (s *Server) Dropped() int64     { return s.dropped.Load() }

func (s *Server) allowed(a netip.Addr) bool {
	if len(s.allow) == 0 {
		return true
	}
	for _, p := range s.allow {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func (s *Server) Run(ctx context.Context) error {
	go func() {
		<-ctx.Done()
		s.conn.Close()
	}()
	buf := make([]byte, 65536)
	for {
		n, addr, err := s.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				return err
			}
		}
		if !s.allowed(addr.Addr().Unmap()) {
			s.dropped.Add(1)
			continue
		}
		if s.curBytes.Load()+int64(n) > int64(s.maxBytes) {
			s.dropped.Add(1)
			continue
		}
		data := make([]byte, n)
		copy(data, buf[:n])
		select {
		case s.out <- Packet{Data: data}:
			s.curBytes.Add(int64(n))
		default:
			s.dropped.Add(1)
		}
	}
}

// Release 在消费者处理完一个包后调用，归还字节配额。
func (s *Server) Release(n int) {
	s.curBytes.Add(-int64(n))
}
