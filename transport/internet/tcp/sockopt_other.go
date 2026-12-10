//go:build !linux && !freebsd && !darwin

package tcp

import (
	"github.com/xray-protect/xray-protect/common/net"
	"github.com/xray-protect/xray-protect/transport/internet/stat"
)

func GetOriginalDestination(conn stat.Connection) (net.Destination, error) {
	return net.Destination{}, nil
}
