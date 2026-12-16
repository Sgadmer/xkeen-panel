package landns

import (
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// The listener must not accept packets on a second interface, even when they
// arrive with private source addresses. Any failure aborts the entire bind.
func deviceConfig(iface string) (net.ListenConfig, error) {
	return net.ListenConfig{Control: func(_, _ string, raw syscall.RawConn) error {
		var sockErr error
		if err := raw.Control(func(fd uintptr) {
			sockErr = unix.SetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE, iface)
		}); err != nil {
			return err
		}
		return sockErr
	}}, nil
}
