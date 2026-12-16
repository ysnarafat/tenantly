// Package filesafety provides fail-closed upload scanning independently of storage.
package filesafety

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

var ErrUnsafe = errors.New("file failed its security scan")
var ErrUnavailable = errors.New("file security scanning is unavailable")
var ErrUnscanned = errors.New("file requires a security scan")

type Scanner interface {
	Scan(context.Context, io.Reader) error
}
type ClamD struct{ Address string }

func Load(required bool) (Scanner, error) {
	address := os.Getenv("ATTACHMENT_SCAN_ADDRESS")
	if address == "" {
		if required {
			return nil, fmt.Errorf("ATTACHMENT_SCAN_ADDRESS is required in production")
		}
		return nil, nil
	}
	if _, _, err := net.SplitHostPort(address); err != nil {
		return nil, fmt.Errorf("invalid ATTACHMENT_SCAN_ADDRESS")
	}
	return &ClamD{Address: address}, nil
}
func (s *ClamD) Scan(ctx context.Context, body io.Reader) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	connection, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", s.Address)
	if err != nil {
		return fmt.Errorf("%w: connection failed", ErrUnavailable)
	}
	defer connection.Close()
	stop := context.AfterFunc(ctx, func() { _ = connection.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = connection.SetDeadline(deadline)
	}
	if _, err = io.WriteString(connection, "zINSTREAM\x00"); err != nil {
		return fmt.Errorf("%w: command failed", ErrUnavailable)
	}
	buffer := make([]byte, 32*1024)
	for {
		count, readErr := body.Read(buffer)
		if count > 0 {
			if err = binary.Write(connection, binary.BigEndian, uint32(count)); err != nil {
				return fmt.Errorf("%w: stream failed", ErrUnavailable)
			}
			if _, err = connection.Write(buffer[:count]); err != nil {
				return fmt.Errorf("%w: stream failed", ErrUnavailable)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if err = binary.Write(connection, binary.BigEndian, uint32(0)); err != nil {
		return fmt.Errorf("%w: stream failed", ErrUnavailable)
	}
	response, err := bufio.NewReader(io.LimitReader(connection, 4096)).ReadString('\x00')
	if err != nil {
		return fmt.Errorf("%w: incomplete result", ErrUnavailable)
	}
	response = strings.TrimSuffix(response, "\x00")
	if response == "stream: OK" {
		return nil
	}
	if strings.HasSuffix(response, " FOUND") {
		return ErrUnsafe
	}
	return fmt.Errorf("%w: scan did not complete", ErrUnavailable)
}
