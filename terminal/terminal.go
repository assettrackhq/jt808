// ABOUTME: The device side of the protocol: register, authenticate, report, answer the platform.
// ABOUTME: It exists so the platform side can be exercised without hardware, and so can yours.
package terminal

import (
	"errors"
	"net"
	"sync"
	"time"

	"github.com/assettrackhq/jt808"
)

// Client is one terminal's connection to a platform. Sending is safe from any
// goroutine; reading belongs to whoever calls Read or Serve.
type Client struct {
	conn    net.Conn
	ident   string
	version jt808.Version
	phone   []byte

	mu     sync.Mutex
	serial uint16
	wbuf   []byte

	scanner *jt808.Scanner
}

// Dial connects to a platform as the terminal with this number.
func Dial(addr, ident string, v jt808.Version) (*Client, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	return New(conn, ident, v), nil
}

// New wraps an existing connection, which is how a test drives one over a pipe.
func New(conn net.Conn, ident string, v jt808.Version) *Client {
	return &Client{
		conn:    conn,
		ident:   ident,
		version: v,
		phone:   jt808.AppendPhone(nil, ident, v.PhoneLen()),
		wbuf:    make([]byte, 0, 256),
		scanner: jt808.NewScanner(conn, 0),
	}
}

func (c *Client) Ident() string { return c.ident }
func (c *Client) Close() error  { return c.conn.Close() }

// Send puts one message on the wire and returns the serial it went out with.
func (c *Client) Send(id jt808.MsgID, body []byte) (uint16, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.serial++
	var err error
	c.wbuf, err = jt808.AppendPacket(c.wbuf[:0], jt808.Header{
		ID:      id,
		Version: c.version,
		Phone:   c.phone,
		Serial:  c.serial,
	}, body)
	if err != nil {
		return 0, err
	}
	_, err = c.conn.Write(c.wbuf)
	return c.serial, err
}

// Read waits for the next message from the platform. It returns nil at a clean close.
func (c *Client) Read() (*jt808.Message, error) {
	if !c.scanner.Scan() {
		if err := c.scanner.Err(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return c.scanner.Message(), nil
}

// Ack answers a platform message the way a terminal does when it has nothing else
// to say.
func (c *Client) Ack(msg *jt808.Message, result uint8) error {
	_, err := c.Send(jt808.MsgTerminalReply, jt808.GeneralReply{
		Serial: msg.Header.Serial,
		ID:     msg.Header.ID,
		Result: result,
	}.AppendBody(nil))
	return err
}

// Register sends a 0x0100 and waits for the platform's answer, returning the
// authentication code.
func (c *Client) Register(r jt808.Register, timeout time.Duration) (string, error) {
	if _, err := c.Send(jt808.MsgRegister, r.AppendBody(nil, c.version)); err != nil {
		return "", err
	}
	deadline := time.Now().Add(timeout)
	for {
		if err := c.conn.SetReadDeadline(deadline); err != nil {
			return "", err
		}
		msg, err := c.Read()
		if err != nil || msg == nil {
			return "", errors.Join(err, errors.New("terminal: no registration answer"))
		}
		if msg.Header.ID != jt808.MsgRegisterReply {
			continue
		}
		var reply jt808.RegisterReply
		if err := reply.Decode(msg.Body); err != nil {
			return "", err
		}
		if reply.Result != jt808.RegisterOK {
			return "", errors.New("terminal: registration refused")
		}
		_ = c.conn.SetReadDeadline(time.Time{})
		return reply.Code, nil
	}
}

// Auth presents the code from registration.
func (c *Client) Auth(code string) error {
	_, err := c.Send(jt808.MsgAuth, jt808.Auth{Code: code, IMEI: c.ident}.AppendBody(nil, c.version))
	return err
}

// Heartbeat is the empty message that keeps the session open.
func (c *Client) Heartbeat() error {
	_, err := c.Send(jt808.MsgHeartbeat, nil)
	return err
}

// Serve reads platform messages until the connection ends. handle answers what it
// knows; returning false leaves the standard acknowledgement to this loop, which is
// what a terminal does for everything it has no specific answer to.
func (c *Client) Serve(handle func(*Client, *jt808.Message) bool) error {
	for {
		msg, err := c.Read()
		if err != nil {
			return err
		}
		if msg == nil {
			return nil
		}
		if handle != nil && handle(c, msg) {
			continue
		}
		if err := c.Ack(msg, jt808.ResultOK); err != nil {
			return err
		}
	}
}
