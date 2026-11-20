package main

import (
	"context"
	"encoding/json/v2"
	"fmt"
	proxymanCommand "github.com/xtls/xray-core/app/proxyman/command"
	statsCommand "github.com/xtls/xray-core/app/stats/command"
	"github.com/xtls/xray-core/common/protocol"
	"github.com/xtls/xray-core/common/serial"
	"github.com/xtls/xray-core/proxy/vless"
	"google.golang.org/grpc"
	"net/url"
	"os"
	"strings"
	"text/template"
)

func initXray() error {
	tmpl, err := template.ParseFS(tmpls, "tmpls/config.json.tmpl")

	if err != nil {
		return err
	}

	f, err := os.Create("/usr/local/etc/xray/config.json")

	if err != nil {
		return err
	}

	clients, err := getClients(context.Background())

	if err != nil {
		return err
	}

	b, err := json.Marshal(clients)

	if err != nil {
		return err
	}

	return tmpl.Execute(f, string(b))
}

func newXrayUser(user *client) error {
	conn, err := grpc.Dial("127.0.0.1:8082", grpc.WithInsecure())

	if err != nil {
		return err
	}

	client := proxymanCommand.NewHandlerServiceClient(conn)

	_, err = client.AlterInbound(context.Background(), &proxymanCommand.AlterInboundRequest{
		Operation: serial.ToTypedMessage(&proxymanCommand.AddUserOperation{
			User: &protocol.User{
				Account: serial.ToTypedMessage(&vless.Account{
					Id: user.ID,
				}),
				Email: user.Email,
			},
		}),
		Tag: "vless",
	})

	return err
}

func deleteXrayUser(email string) error {
	conn, err := grpc.Dial("127.0.0.1:8082", grpc.WithInsecure())

	if err != nil {
		return err
	}

	client := proxymanCommand.NewHandlerServiceClient(conn)

	_, err = client.AlterInbound(context.Background(), &proxymanCommand.AlterInboundRequest{
		Operation: serial.ToTypedMessage(&proxymanCommand.RemoveUserOperation{
			Email: email,
		}),
		Tag: "vless",
	})

	return err
}

func getXrayOnline() ([]string, error) {
	conn, err := grpc.Dial("127.0.0.1:8082", grpc.WithInsecure())

	if err != nil {
		return nil, err
	}

	client := statsCommand.NewStatsServiceClient(conn)

	resp, err := client.GetAllOnlineUsers(context.Background(), &statsCommand.GetAllOnlineUsersRequest{})

	if err != nil {
		return nil, err
	}

	emails := []string{}

	for _, user := range resp.Users {
		s := strings.Split(user, ">>>")

		emails = append(emails, s[1])
	}

	return emails, nil
}

func getXrayStats() (map[string]*stat, error) {
	conn, err := grpc.Dial("127.0.0.1:8082", grpc.WithInsecure())

	if err != nil {
		return nil, err
	}

	client := statsCommand.NewStatsServiceClient(conn)

	resp, err := client.QueryStats(context.Background(), &statsCommand.QueryStatsRequest{
		Pattern: "",
		Reset_:  true,
	})

	if err != nil {
		return nil, err
	}

	stats := map[string]*stat{}

	for _, s := range resp.GetStat() {
		components := strings.Split(s.Name, ">>>")

		email := components[1]
		traffic := components[3]

		if _, ok := stats[email]; !ok {
			stats[email] = &stat{}
		}

		switch {
		case traffic == "downlink":
			stats[email].Down = s.Value
		case traffic == "uplink":
			stats[email].Up = s.Value
		}
	}

	return stats, nil
}

func vlessLink(id string) (string, error) {
	config, err := getConfig(context.Background())

	if err != nil {
		return "", err
	}

	v := url.Values{}

	v.Set("alpn", "h3")
	v.Set("encryption", "none")
	v.Set("path", "/vless")
	v.Set("security", "tls")
	v.Set("sni", config.Domain)
	v.Set("type", "xhttp")

	u := &url.URL{
		Scheme:   "vless",
		User:     url.User(id),
		Host:     fmt.Sprintf("%s:443", config.Domain),
		Fragment: config.Domain,
		RawQuery: v.Encode(),
	}

	return u.String(), nil
}
