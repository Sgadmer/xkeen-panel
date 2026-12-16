//go:build !linux

package landns

import (
	"errors"
	"net"
)

func deviceConfig(string) (net.ListenConfig, error) {
	return net.ListenConfig{}, errors.New("привязка DNS к сетевому интерфейсу требует Linux")
}
