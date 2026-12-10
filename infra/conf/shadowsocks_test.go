package conf_test

import (
	"testing"

	"github.com/xray-protect/xray-protect/common/net"
	"github.com/xray-protect/xray-protect/common/protocol"
	"github.com/xray-protect/xray-protect/common/serial"
	. "github.com/xray-protect/xray-protect/infra/conf"
	"github.com/xray-protect/xray-protect/proxy/shadowsocks"
)

func TestShadowsocksServerConfigParsing(t *testing.T) {
	creator := func() Buildable {
		return new(ShadowsocksServerConfig)
	}

	runMultiTestCase(t, []TestCase{
		{
			Input: `{
				"method": "aes-256-GCM",
				"password": "xray-password"
			}`,
			Parser: loadJSON(creator),
			Output: &shadowsocks.ServerConfig{
				Users: []*protocol.User{{
					Account: serial.ToTypedMessage(&shadowsocks.Account{
						CipherType: shadowsocks.CipherType_AES_256_GCM,
						Password:   "xray-password",
					}),
				}},
				Network: []net.Network{net.Network_TCP},
			},
		},
	})
}
