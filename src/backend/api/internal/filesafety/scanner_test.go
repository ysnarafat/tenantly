package filesafety_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/filesafety"
)

func TestClamDStream(t *testing.T) {
	for _, test := range []struct {
		name, response string
		want           error
	}{
		{"clean", "stream: OK\x00", nil},
		{"infected", "stream: Test-Signature FOUND\x00", filesafety.ErrUnsafe},
		{"error", "stream: size limit exceeded ERROR\x00", filesafety.ErrUnavailable},
		{"truncated", "stream: OK", filesafety.ErrUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			defer listener.Close()
			payload := bytes.Repeat([]byte("document"), 10000)
			received := make(chan []byte, 1)
			go func() {
				connection, err := listener.Accept()
				if err != nil {
					return
				}
				defer connection.Close()
				_ = connection.SetDeadline(time.Now().Add(5 * time.Second))
				reader := bufio.NewReader(connection)
				command, _ := reader.ReadString(0)
				if command != "zINSTREAM\x00" {
					received <- nil
					return
				}
				var data []byte
				for {
					var size uint32
					if binary.Read(reader, binary.BigEndian, &size) != nil || size > 32768 {
						received <- nil
						return
					}
					if size == 0 {
						break
					}
					chunk := make([]byte, size)
					if _, err := io.ReadFull(reader, chunk); err != nil {
						received <- nil
						return
					}
					data = append(data, chunk...)
				}
				received <- data
				_, _ = io.WriteString(connection, test.response)
			}()
			err = (&filesafety.ClamD{Address: listener.Addr().String()}).Scan(context.Background(), bytes.NewReader(payload))
			if test.want == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, test.want)
			}
			require.Equal(t, payload, <-received)
		})
	}
}

func TestScannerConfiguration(t *testing.T) {
	t.Setenv("ATTACHMENT_SCAN_ADDRESS", "")
	_, err := filesafety.Load(true)
	require.Error(t, err)
	scanner, err := filesafety.Load(false)
	require.NoError(t, err)
	require.Nil(t, scanner)
	t.Setenv("ATTACHMENT_SCAN_ADDRESS", "not-a-host-port")
	_, err = filesafety.Load(false)
	require.Error(t, err)
}

// The local smoke-test daemon uses a tiny test-only signature database.
func TestClamDLive(t *testing.T) {
	address := os.Getenv("ATTACHMENT_TEST_SCAN_ADDRESS")
	if address == "" {
		t.Skip("set ATTACHMENT_TEST_SCAN_ADDRESS for a local daemon using the documented test signature")
	}
	host, _, err := net.SplitHostPort(address)
	require.NoError(t, err)
	require.Contains(t, []string{"127.0.0.1", "localhost", "::1"}, host)
	scanner := &filesafety.ClamD{Address: address}
	require.NoError(t, scanner.Scan(context.Background(), strings.NewReader("%PDF-1.4 clean test document")))
	require.ErrorIs(t, scanner.Scan(context.Background(), strings.NewReader("%PDF-1.4 TenantlyAVTestPayload")), filesafety.ErrUnsafe)
}
