package core_test

import (
	"testing"

	"github.com/xray-protect/xray-protect/app/dispatcher"
	"github.com/xray-protect/xray-protect/app/proxyman"
	"github.com/xray-protect/xray-protect/common"
	"github.com/xray-protect/xray-protect/common/net"
	"github.com/xray-protect/xray-protect/common/protocol"
	"github.com/xray-protect/xray-protect/common/serial"
	"github.com/xray-protect/xray-protect/common/uuid"
	. "github.com/xray-protect/xray-protect/core"
	"github.com/xray-protect/xray-protect/features/dns"
	"github.com/xray-protect/xray-protect/features/dns/localdns"
	_ "github.com/xray-protect/xray-protect/main/distro/all"
	"github.com/xray-protect/xray-protect/proxy/dokodemo"
	"github.com/xray-protect/xray-protect/proxy/vmess"
	"github.com/xray-protect/xray-protect/proxy/vmess/outbound"
	"github.com/xray-protect/xray-protect/testing/servers/tcp"
	"google.golang.org/protobuf/proto"
)

func TestXrayDependency(t *testing.T) {
	instance := new(Instance)

	wait := make(chan bool, 1)
	instance.RequireFeatures(func(d dns.Client) {
		if d == nil {
			t.Error("expected dns client fulfilled, but actually nil")
		}
		wait <- true
	}, false)
	instance.AddFeature(localdns.New())
	<-wait
}

func TestXrayClose(t *testing.T) {
	port := tcp.PickPort()

	userID := uuid.New()
	config := &Config{
		App: []*serial.TypedMessage{
			serial.ToTypedMessage(&dispatcher.Config{}),
			serial.ToTypedMessage(&proxyman.InboundConfig{}),
			serial.ToTypedMessage(&proxyman.OutboundConfig{}),
		},
		Inbound: []*InboundHandlerConfig{
			{
				ReceiverSettings: serial.ToTypedMessage(&proxyman.ReceiverConfig{
					PortList: &net.PortList{
						Range: []*net.PortRange{net.SinglePortRange(port)},
					},
					Listen: net.NewIPOrDomain(net.LocalHostIP),
				}),
				ProxySettings: serial.ToTypedMessage(&dokodemo.Config{
					RewriteAddress:  net.NewIPOrDomain(net.LocalHostIP),
					RewritePort:     uint32(0),
					AllowedNetworks: []net.Network{net.Network_TCP},
				}),
			},
		},
		Outbound: []*OutboundHandlerConfig{
			{
				ProxySettings: serial.ToTypedMessage(&outbound.Config{
					Receiver: &protocol.ServerEndpoint{
						Address: net.NewIPOrDomain(net.LocalHostIP),
						Port:    uint32(0),
						User: &protocol.User{
							Account: serial.ToTypedMessage(&vmess.Account{
								Id: userID.String(),
							}),
						},
					},
				}),
			},
		},
	}

	cfgBytes, err := proto.Marshal(config)
	common.Must(err)

	server, err := StartInstance("protobuf", cfgBytes)
	common.Must(err)
	server.Close()
}
