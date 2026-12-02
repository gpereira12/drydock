//go:build !windows

package docker

import (
	"context"
	"fmt"
	"net"
)

func dialNpipe(_ context.Context, endpoint string) (net.Conn, error) {
	return nil, fmt.Errorf("windows named pipes are not supported on this OS: %s", endpoint)
}
