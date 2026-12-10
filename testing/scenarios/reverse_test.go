package scenarios

import (
	"testing"
	"time"

	"github.com/xray-protect/xray-protect/app/proxyman"
	"github.com/xray-protect/xray-protect/app/router"
	"github.com/xray-protect/xray-protect/common"
	"github.com/xray-protect/xray-protect/common/net"
	"github.com/xray-protect/xray-protect/common/protocol"
	"github.com/xray-protect/xray-protect/common/retry"
	"github.com/xray-protect/xray-protect/common/serial"
	"github.com/xray-protect/xray-protect/common/uuid"
	core "github.com/xray-protect/xray-protect/core"
	"github.com/xray-protect/xray-protect/proxy/dokodemo"
	"github.com/xray-protect/xray-protect/proxy/freedom"
	"github.com/xray-protect/xray-protect/proxy/vless"
	"github.com/xray-protect/xray-protect/proxy/vless/inbound"
	"github.com/xray-protect/xray-protect/proxy/vless/outbound"
	"github.com/xray-protect/xray-protect/testing/servers/tcp"
	"golang.org/x/sync/errgroup"
)

func TestReverseProxy(t *testing.T) {
	t.Parallel()
	tcpServer := tcp.Server{
		MsgProcessor: xor,
	}
	dest, err := tcpServer.Start()
	common.Must(err)

	defer tcpServer.Close()

	userID := protocol.NewID(uuid.New())
	externalPort := pickPort(t)
	reversePort := pickPort(t)

	serverConfig := &core.Config{
		App: []*serial.TypedMessage{
			serial.ToTypedMessage(&router.Config{
				Rule: []*router.RoutingRule{
					{
						InboundTag: []string{"external"},
						TargetTag: &router.RoutingRule_Tag{
							Tag: "portal",
						},
					},
				},
			}),
		},
		Inbound: []*core.InboundHandlerConfig{
			{
				Tag: "external",
				ReceiverSettings: serial.ToTypedMessage(&proxyman.ReceiverConfig{
					PortList: &net.PortList{Range: []*net.PortRange{net.SinglePortRange(externalPort)}},
					Listen:   net.NewIPOrDomain(net.LocalHostIP),
				}),
				ProxySettings: serial.ToTypedMessage(&dokodemo.Config{
					RewriteAddress:  net.NewIPOrDomain(dest.Address),
					RewritePort:     uint32(dest.Port),
					AllowedNetworks: []net.Network{net.Network_TCP},
				}),
			},
			{
				ReceiverSettings: serial.ToTypedMessage(&proxyman.ReceiverConfig{
					PortList: &net.PortList{Range: []*net.PortRange{net.SinglePortRange(reversePort)}},
					Listen:   net.NewIPOrDomain(net.LocalHostIP),
				}),
				ProxySettings: serial.ToTypedMessage(&inbound.Config{
					Users: []*protocol.User{
						{
							Account: serial.ToTypedMessage(&vless.Account{
								Id:      userID.String(),
								Reverse: &vless.Reverse{Tag: "portal"},
							}),
						},
					},
				}),
			},
		},
		Outbound: []*core.OutboundHandlerConfig{
			{
				ProxySettings: serial.ToTypedMessage(&freedom.Config{Firewall: []*freedom.FirewallConfig{{Action: freedom.RuleAction_Block, Delay: &freedom.Range{}}}}),
			},
		},
	}

	clientPort := pickPort(t)
	clientConfig := &core.Config{
		App: []*serial.TypedMessage{
			serial.ToTypedMessage(&router.Config{
				Rule: []*router.RoutingRule{
					{
						InboundTag: []string{"bridge"},
						TargetTag: &router.RoutingRule_Tag{
							Tag: "freedom",
						},
					},
				},
			}),
		},
		Inbound: []*core.InboundHandlerConfig{
			{
				ReceiverSettings: serial.ToTypedMessage(&proxyman.ReceiverConfig{
					PortList: &net.PortList{Range: []*net.PortRange{net.SinglePortRange(clientPort)}},
					Listen:   net.NewIPOrDomain(net.LocalHostIP),
				}),
				ProxySettings: serial.ToTypedMessage(&dokodemo.Config{
					RewriteAddress:  net.NewIPOrDomain(dest.Address),
					RewritePort:     uint32(dest.Port),
					AllowedNetworks: []net.Network{net.Network_TCP},
				}),
			},
		},
		Outbound: []*core.OutboundHandlerConfig{
			{
				Tag:           "freedom",
				ProxySettings: serial.ToTypedMessage(&freedom.Config{Firewall: []*freedom.FirewallConfig{{Action: freedom.RuleAction_Allow}}}),
			},
			{
				Tag: "reverse",
				ProxySettings: serial.ToTypedMessage(&outbound.Config{
					Vnext: &protocol.ServerEndpoint{
						Address: net.NewIPOrDomain(net.LocalHostIP),
						Port:    uint32(reversePort),
						User: &protocol.User{
							Account: serial.ToTypedMessage(&vless.Account{
								Id:      userID.String(),
								Reverse: &vless.Reverse{Tag: "bridge"},
							}),
						},
					},
				}),
			},
		},
	}

	servers, err := InitializeServerConfigs(serverConfig, clientConfig)
	common.Must(err)

	defer CloseAllServers(servers)

	if err := retry.Timed(40, 100).On(testTCPConn(externalPort, 1, time.Second)); err != nil {
		t.Fatal(err)
	}

	var errg errgroup.Group
	for range 4 {
		errg.Go(testTCPConn(externalPort, 64*1024, time.Second*10))
	}

	if err := errg.Wait(); err != nil {
		t.Fatal(err)
	}
}
