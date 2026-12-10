package all

import (
	// The following are necessary as they register handlers in their init functions.

	// Mandatory features. Can't remove unless there are replacements.
	_ "github.com/xray-protect/xray-protect/app/dispatcher"
	_ "github.com/xray-protect/xray-protect/app/proxyman/inbound"
	_ "github.com/xray-protect/xray-protect/app/proxyman/outbound"

	// Default commander and all its services. This is an optional feature.
	_ "github.com/xray-protect/xray-protect/app/commander"
	_ "github.com/xray-protect/xray-protect/app/log/command"
	_ "github.com/xray-protect/xray-protect/app/proxyman/command"
	_ "github.com/xray-protect/xray-protect/app/stats/command"

	// Developer preview services
	_ "github.com/xray-protect/xray-protect/app/observatory/command"

	// Other optional features.
	_ "github.com/xray-protect/xray-protect/app/dns"
	_ "github.com/xray-protect/xray-protect/app/dns/fakedns"
	_ "github.com/xray-protect/xray-protect/app/geodata"
	_ "github.com/xray-protect/xray-protect/app/log"
	_ "github.com/xray-protect/xray-protect/app/metrics"
	_ "github.com/xray-protect/xray-protect/app/policy"
	_ "github.com/xray-protect/xray-protect/app/router"
	_ "github.com/xray-protect/xray-protect/app/stats"

	// Fix dependency cycle caused by core import in internet package
	_ "github.com/xray-protect/xray-protect/transport/internet/tagged/taggedimpl"

	// Developer preview features
	_ "github.com/xray-protect/xray-protect/app/observatory"

	// Inbound and outbound proxies.
	_ "github.com/xray-protect/xray-protect/proxy/dns"
	_ "github.com/xray-protect/xray-protect/proxy/dokodemo"
	_ "github.com/xray-protect/xray-protect/proxy/freedom"
	_ "github.com/xray-protect/xray-protect/proxy/http"
	_ "github.com/xray-protect/xray-protect/proxy/loopback"
	_ "github.com/xray-protect/xray-protect/proxy/masque"
	_ "github.com/xray-protect/xray-protect/proxy/shadowsocks"
	_ "github.com/xray-protect/xray-protect/proxy/socks"
	_ "github.com/xray-protect/xray-protect/proxy/trojan"
	_ "github.com/xray-protect/xray-protect/proxy/vless/inbound"
	_ "github.com/xray-protect/xray-protect/proxy/vless/outbound"
	_ "github.com/xray-protect/xray-protect/proxy/vmess/inbound"
	_ "github.com/xray-protect/xray-protect/proxy/vmess/outbound"
	_ "github.com/xray-protect/xray-protect/proxy/wireguard"

	// Transports
	_ "github.com/xray-protect/xray-protect/transport/internet/grpc"
	_ "github.com/xray-protect/xray-protect/transport/internet/httpupgrade"
	_ "github.com/xray-protect/xray-protect/transport/internet/kcp"
	_ "github.com/xray-protect/xray-protect/transport/internet/masque"
	_ "github.com/xray-protect/xray-protect/transport/internet/reality"
	_ "github.com/xray-protect/xray-protect/transport/internet/splithttp"
	_ "github.com/xray-protect/xray-protect/transport/internet/tcp"
	_ "github.com/xray-protect/xray-protect/transport/internet/tls"
	_ "github.com/xray-protect/xray-protect/transport/internet/udp"
	_ "github.com/xray-protect/xray-protect/transport/internet/websocket"
	_ "github.com/xray-protect/xray-protect/transport/internet/xdrive"

	// Transport headers
	_ "github.com/xray-protect/xray-protect/transport/internet/headers/http"
	_ "github.com/xray-protect/xray-protect/transport/internet/headers/noop"

	// JSON & TOML & YAML
	_ "github.com/xray-protect/xray-protect/main/json"
	_ "github.com/xray-protect/xray-protect/main/toml"
	_ "github.com/xray-protect/xray-protect/main/yaml"

	// Load config from file or http(s)
	_ "github.com/xray-protect/xray-protect/main/confloader/external"

	// Commands
	_ "github.com/xray-protect/xray-protect/main/commands/all"
)
