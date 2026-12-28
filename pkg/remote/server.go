package remote

import (
	"net"
	"sync"
	"sync/atomic"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

const inputQueueCap = 32

// Server streams UI command buffers over plain TCP to one mirror client at a time
// (works over LAN or `adb reverse tcp:7777 tcp:7777`).
type Server struct {
	ln       net.Listener
	enc      Encoder
	frameID  uint64
	closed   atomic.Bool
	clients  atomic.Int32
	notifyCh chan struct{}
	doneCh   chan struct{}

	mu          sync.Mutex
	conn        net.Conn
	lastHash    uint64
	hasCached   bool
	latestPkt   []byte
	sendScratch []byte

	inMu    sync.Mutex
	inQueue [inputQueueCap]InputEvent
	inHead  int
	inTail  int
	inCount int
}

// Listen starts a non-blocking TCP mirror server on addr (e.g. ":7777" or "127.0.0.1:0").
func Listen(addr string) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s := &Server{
		ln:       ln,
		notifyCh: make(chan struct{}, 1),
		doneCh:   make(chan struct{}),
	}
	go s.acceptLoop()
	go s.writeLoop()
	return s, nil
}

// Addr returns the listening address string (useful with ":0").
func (s *Server) Addr() string {
	if s == nil || s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// ClientCount returns the number of currently connected mirror clients (0 or 1).
func (s *Server) ClientCount() int {
	if s == nil {
		return 0
	}
	return int(s.clients.Load())
}

// Close shuts down the listener and any active client connection.
func (s *Server) Close() error {
	if s == nil || !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	err := s.ln.Close()
	s.mu.Lock()
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
	s.mu.Unlock()
	close(s.doneCh)
	return err
}

// Publish hashes and encodes a frame if it differs from the previous frame.
// Never blocks the UI render loop even on a slow network or idle client.
func (s *Server) Publish(width, height int, scale float32, cmds []render.DrawCmd, text []byte) bool {
	if s == nil || s.closed.Load() {
		return false
	}
	h := HashFrame(cmds, text)
	s.mu.Lock()
	if s.hasCached && h == s.lastHash {
		s.mu.Unlock()
		return false
	}
	s.lastHash = h
	s.mu.Unlock()

	s.frameID++
	pkt, err := s.enc.EncodeFrame(Frame{
		FrameID: s.frameID,
		Width:   uint32(width),
		Height:  uint32(height),
		Scale:   scale,
		Cmds:    cmds,
		Text:    text,
	})
	if err != nil {
		return false
	}

	s.mu.Lock()
	if cap(s.latestPkt) < len(pkt) {
		s.latestPkt = make([]byte, len(pkt))
	} else {
		s.latestPkt = s.latestPkt[:len(pkt)]
	}
	copy(s.latestPkt, pkt)
	s.hasCached = true
	s.mu.Unlock()

	select {
	case s.notifyCh <- struct{}{}:
	default:
	}
	return true
}

// DrainInput applies queued client input events into dst with strictly zero allocations.
func (s *Server) DrainInput(dst *core.InputSnapshot) bool {
	if s == nil || dst == nil {
		return false
	}
	s.inMu.Lock()
	if s.inCount == 0 {
		s.inMu.Unlock()
		return false
	}
	applied := false
	for s.inCount > 0 {
		ev := s.inQueue[s.inHead]
		s.inHead = (s.inHead + 1) % inputQueueCap
		s.inCount--
		dst.MouseX = int(ev.MouseX)
		dst.MouseY = int(ev.MouseY)
		dst.MouseDown = ev.MouseDown
		if ev.Clicked {
			dst.Clicked = true
		}
		if ev.RightClicked {
			dst.RightClicked = true
		}
		if ev.ScrollY != 0 {
			dst.ScrollY += int(ev.ScrollY)
		}
		if ev.KeyPressed != 0 {
			dst.KeyPressed = core.Key(ev.KeyPressed)
		}
		dst.Mods = core.ModMask(ev.Mods)
		if ev.Resized {
			dst.Resized = true
		}
		if ev.TextUTF8 != "" {
			dst.TextUTF8 += ev.TextUTF8
		}
		applied = true
	}
	s.inMu.Unlock()
	return applied
}

func (s *Server) pushInput(ev InputEvent) {
	s.inMu.Lock()
	if s.inCount < inputQueueCap {
		s.inQueue[s.inTail] = ev
		s.inTail = (s.inTail + 1) % inputQueueCap
		s.inCount++
	} else {
		// Drop oldest to keep pointer responsive.
		s.inQueue[s.inTail] = ev
		s.inTail = (s.inTail + 1) % inputQueueCap
		s.inHead = (s.inHead + 1) % inputQueueCap
	}
	s.inMu.Unlock()
}

func (s *Server) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			if s.closed.Load() {
				return
			}
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}

		// Replace any previous client, reset lastHash so host re-publishes on next frame,
		// and immediately push the latest cached frame so even an idle host updates the client.
		s.mu.Lock()
		if s.conn != nil {
			_ = s.conn.Close()
		}
		s.conn = conn
		s.lastHash = 0
		hasCached := s.hasCached && len(s.latestPkt) > 0
		s.mu.Unlock()
		s.clients.Store(1)

		if hasCached {
			select {
			case s.notifyCh <- struct{}{}:
			default:
			}
		}

		go s.readLoop(conn)
	}
}

func (s *Server) writeLoop() {
	for {
		select {
		case <-s.doneCh:
			return
		case <-s.notifyCh:
			s.mu.Lock()
			conn := s.conn
			if conn == nil || len(s.latestPkt) == 0 {
				s.mu.Unlock()
				continue
			}
			if cap(s.sendScratch) < len(s.latestPkt) {
				s.sendScratch = make([]byte, len(s.latestPkt))
			} else {
				s.sendScratch = s.sendScratch[:len(s.latestPkt)]
			}
			copy(s.sendScratch, s.latestPkt)
			s.mu.Unlock()

			if err := writePacket(conn, s.sendScratch); err != nil {
				s.dropConn(conn)
			}
		}
	}
}

func (s *Server) readLoop(conn net.Conn) {
	var dec Decoder
	var scratch []byte
	for {
		pkt, err := readPacket(conn, &scratch)
		if err != nil {
			s.dropConn(conn)
			return
		}
		ev, err := dec.DecodeInput(pkt)
		if err != nil {
			continue
		}
		s.pushInput(ev)
	}
}

func (s *Server) dropConn(conn net.Conn) {
	_ = conn.Close()
	s.mu.Lock()
	if s.conn == conn {
		s.conn = nil
		s.clients.Store(0)
	}
	s.mu.Unlock()
}
