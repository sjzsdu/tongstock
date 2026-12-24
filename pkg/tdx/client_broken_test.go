package tdx

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

func TestInvalidateLockedClosesAndMarksBroken(t *testing.T) {
	client, conn := newTrackedClient()

	client.mu.Lock()
	client.invalidateLocked()
	client.mu.Unlock()

	if !client.broken {
		t.Fatal("broken = false, want true after invalidation")
	}
	if !conn.closed.Load() {
		t.Fatal("connection was not closed on invalidation")
	}
}

func TestSendOnBrokenClientWithoutRedialReportsError(t *testing.T) {
	client, _ := newTrackedClient()

	client.mu.Lock()
	client.invalidateLocked()
	client.mu.Unlock()

	if _, err := client.send(protocol.MHeart.Frame()); err == nil {
		t.Fatal("send() on broken client error = nil, want connection invalid error")
	} else if !strings.Contains(err.Error(), "失效") {
		t.Fatalf("send() error = %v, want explicit invalid-connection error", err)
	}
}

// encodeTestResponse builds a TDX response frame the way a server does.
func encodeTestResponse(msgID uint32, typ uint16, payload []byte) []byte {
	out := make([]byte, 16+len(payload))
	binary.BigEndian.PutUint32(out[:4], protocol.PrefixResp)
	out[4] = 0x01
	binary.LittleEndian.PutUint32(out[5:9], msgID)
	binary.LittleEndian.PutUint16(out[10:12], typ)
	binary.LittleEndian.PutUint16(out[12:14], uint16(len(payload)))
	binary.LittleEndian.PutUint16(out[14:16], uint16(len(payload)))
	copy(out[16:], payload)
	return out
}

// readTestRequest reads one request frame written by Frame.Bytes.
func readTestRequest(r io.Reader) (uint16, error) {
	header := make([]byte, 12)
	if _, err := io.ReadFull(r, header); err != nil {
		return 0, err
	}
	length := binary.LittleEndian.Uint16(header[6:8])
	if length < 2 {
		return 0, io.ErrUnexpectedEOF
	}
	body := make([]byte, length-2)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(header[10:12]), nil
}

// A successful reconnect must return the retried response body. Returning
// (nil, nil) here made the K-line decoder report「数据长度不足」, which
// surfaced in the signal screen as upstream_unavailable: 数据长度不足.
func TestReconnectAndRetryReturnsTheResponsePayload(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	payload := []byte{0x01, 0x00}                                // one K-line record follows
	payload = append(payload, []byte{0x68, 0x29, 0x35, 0x01}...) // 20261224
	payload = append(payload, []byte{0x90, 0x9c, 0x01}...)       // open 10.000
	payload = append(payload, []byte{0x80, 0x00, 0x00}...)       // close delta 0
	payload = append(payload, []byte{0x80, 0x00, 0x00}...)       // high delta 0
	payload = append(payload, []byte{0x80, 0x00, 0x00}...)       // low delta 0
	payload = append(payload, make([]byte, 8)...)

	serverErr := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()
		if _, err := readTestRequest(conn); err != nil { // connect frame
			serverErr <- err
			return
		}
		if _, err := conn.Write(encodeTestResponse(1, protocol.TypeConnect, make([]byte, 68))); err != nil {
			serverErr <- err
			return
		}
		typ, err := readTestRequest(conn) // retried frame
		if err != nil {
			serverErr <- err
			return
		}
		if typ != protocol.TypeKline {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		_, err = conn.Write(encodeTestResponse(2, protocol.TypeKline, payload))
		serverErr <- err
	}()

	client := &Client{
		broken: true, redial: true, hosts: []string{ln.Addr().String()},
		done: make(chan struct{}),
	}
	defer client.Close()

	frame, err := protocol.MKline.Frame(protocol.TypeKlineDay, "000001", 0, 800)
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.send(frame)
	if err != nil {
		t.Fatalf("send() after reconnect error = %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("send() payload = %x, want %x", got, payload)
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("test server error = %v", err)
	}
	klines, err := protocol.MKline.Decode(got, protocol.TypeKlineDay)
	if err != nil {
		t.Fatalf("decoding the reconnected response: %v", err)
	}
	if len(klines) != 1 || klines[0].Close != 10 {
		t.Fatalf("decoded klines = %+v, want one bar at 10.00", klines)
	}
}
