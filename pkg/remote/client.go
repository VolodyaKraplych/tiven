package remote

import (
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// FrameInfo describes metadata of a received mirror frame.
type FrameInfo struct {
	FrameID uint64
	Width   int
	Height  int
	Scale   float32
}

// Client connects to a remote.Server over TCP, receives streamed DrawCmd frames
// into a double-buffered slot, and sends input events back to the host.
type Client struct {
	addr      string
	retry     time.Duration
	connMu    sync.Mutex
	conn      net.Conn
	enc       Encoder
	writeMu   sync.Mutex
	closed    atomic.Bool
	connected atomic.Bool

	snapMu   sync.Mutex
	snapInit bool
	snapMX   int
	snapMY   int
	snapDown bool

	mu     sync.Mutex
	hasNew bool
	latest Frame
	cmds   []render.DrawCmd
	text   []byte
}

// Dial connects to a tiven mirror host (e.g. "127.0.0.1:7777").
func Dial(addr string) (*Client, error) {
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return nil, err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	c := &Client{addr: addr, conn: conn}
	c.connected.Store(true)
	go c.readLoop(conn)
	return c, nil
}

// DialAutoReconnect creates a Client that keeps reconnecting to addr until Close is called.
func DialAutoReconnect(addr string, retryInterval time.Duration) *Client {
	if retryInterval <= 0 {
		retryInterval = 250 * time.Millisecond
	}
	c := &Client{addr: addr, retry: retryInterval}
	go c.reconnectLoop()
	return c
}

// Connected reports whether the TCP connection is currently active.
func (c *Client) Connected() bool {
	return c != nil && c.connected.Load()
}

// Closed reports whether Close has been called on the client.
func (c *Client) Closed() bool {
	return c == nil || c.closed.Load()
}

// Close disconnects the client cleanly and stops any reconnect loop.
func (c *Client) Close() error {
	if c == nil || !c.closed.CompareAndSwap(false, true) {
		return nil
	}
	c.connected.Store(false)
	c.connMu.Lock()
	conn := c.conn
	c.conn = nil
	c.connMu.Unlock()
	if conn != nil {
		return conn.Close()
	}
	return nil
}

// TakeLatest loads the most recently received frame into dst (non-blocking).
func (c *Client) TakeLatest(dst *render.UIBuilder) (FrameInfo, bool) {
	if c == nil || dst == nil {
		return FrameInfo{}, false
	}
	c.mu.Lock()
	if !c.hasNew {
		c.mu.Unlock()
		return FrameInfo{}, false
	}
	c.hasNew = false
	info := FrameInfo{
		FrameID: c.latest.FrameID,
		Width:   int(c.latest.Width),
		Height:  int(c.latest.Height),
		Scale:   c.latest.Scale,
	}
	dst.LoadRaw(info.Scale, c.cmds, c.text)
	c.mu.Unlock()
	return info, true
}

// TakeLatestRaw copies the most recently received raw frame into dstCmds and dstText (non-blocking).
func (c *Client) TakeLatestRaw(dstCmds *[]render.DrawCmd, dstText *[]byte) (FrameInfo, bool) {
	if c == nil || dstCmds == nil || dstText == nil {
		return FrameInfo{}, false
	}
	c.mu.Lock()
	if !c.hasNew {
		c.mu.Unlock()
		return FrameInfo{}, false
	}
	c.hasNew = false
	info := FrameInfo{
		FrameID: c.latest.FrameID,
		Width:   int(c.latest.Width),
		Height:  int(c.latest.Height),
		Scale:   c.latest.Scale,
	}
	*dstCmds = append((*dstCmds)[:0], c.cmds...)
	*dstText = append((*dstText)[:0], c.text...)
	c.mu.Unlock()
	return info, true
}

// SendSnapshot tracks pointer position and button state internally and forwards
// meaningful input transitions (including MouseDown/MouseUp without motion and Resized) to the host.
func (c *Client) SendSnapshot(in *core.InputSnapshot) error {
	if c == nil || in == nil || !c.connected.Load() {
		return nil
	}
	c.snapMu.Lock()
	moved := in.MouseX != c.snapMX || in.MouseY != c.snapMY
	downChanged := in.MouseDown != c.snapDown
	send := !c.snapInit || moved || downChanged || in.Clicked || in.RightClicked ||
		in.ScrollY != 0 || in.KeyPressed != 0 || in.TextUTF8 != "" || in.Resized
	if send {
		c.snapInit = true
		c.snapMX = in.MouseX
		c.snapMY = in.MouseY
		c.snapDown = in.MouseDown
	}
	c.snapMu.Unlock()
	if !send {
		return nil
	}
	return c.SendInput(InputEvent{
		MouseX:       int32(in.MouseX),
		MouseY:       int32(in.MouseY),
		ScrollY:      int32(in.ScrollY),
		KeyPressed:   int32(in.KeyPressed),
		Mods:         int32(in.Mods),
		Width:        int32(in.Width),
		Height:       int32(in.Height),
		Scale:        in.EffectiveScale(),
		MouseDown:    in.MouseDown,
		Clicked:      in.Clicked,
		RightClicked: in.RightClicked,
		Resized:      in.Resized,
		TextUTF8:     in.TextUTF8,
	})
}

// SendInput encodes and sends a compact input event to the mirror host.
func (c *Client) SendInput(ev InputEvent) error {
	if c == nil || !c.connected.Load() {
		return net.ErrClosed
	}
	c.connMu.Lock()
	conn := c.conn
	c.connMu.Unlock()
	if conn == nil {
		return net.ErrClosed
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	pkt := c.enc.EncodeInput(ev)
	if err := writePacket(conn, pkt); err != nil {
		c.connected.Store(false)
		return err
	}
	return nil
}

func (c *Client) reconnectLoop() {
	for !c.closed.Load() {
		conn, err := net.DialTimeout("tcp", c.addr, 2*time.Second)
		if err != nil {
			time.Sleep(c.retry)
			continue
		}
		if c.closed.Load() {
			_ = conn.Close()
			return
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		c.connMu.Lock()
		c.conn = conn
		c.connMu.Unlock()
		c.connected.Store(true)
		c.readLoop(conn)
		c.connMu.Lock()
		if c.conn == conn {
			c.conn = nil
		}
		c.connMu.Unlock()
		_ = conn.Close()
		if !c.closed.Load() {
			time.Sleep(c.retry)
		}
	}
}

func (c *Client) readLoop(conn net.Conn) {
	var dec Decoder
	var scratch []byte
	for {
		pkt, err := readPacket(conn, &scratch)
		if err != nil {
			c.connected.Store(false)
			return
		}
		f, err := dec.DecodeFrame(pkt)
		if err != nil {
			continue
		}
		c.mu.Lock()
		c.cmds = append(c.cmds[:0], f.Cmds...)
		c.text = append(c.text[:0], f.Text...)
		c.latest = Frame{
			FrameID: f.FrameID,
			Width:   f.Width,
			Height:  f.Height,
			Scale:   f.Scale,
		}
		c.hasNew = true
		c.mu.Unlock()
	}
}
