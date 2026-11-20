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

func initXray(ctx context.Context, s *server) error {
	tmpl, err := template.ParseFS(tmpls, "tmpls/config.json.tmpl")

	if err != nil {
		return fmt.Errorf("xray: %w", err)
	}

	f, err := os.Create("/usr/local/etc/xray/config.json")

	if err != nil {
		return fmt.Errorf("xray: %w", err)
	}

	clients, err := s.clientModel.all(ctx)

	if err != nil {
		return fmt.Errorf("xray: %w", err)
	}

	b, err := json.Marshal(clients)

	if err != nil {
		return fmt.Errorf("xray: %w", err)
	}

	if err := tmpl.Execute(f, string(b)); err != nil {
		return fmt.Errorf("xray: %w", err)
	}

	return nil
}

func newXrayUser(ctx context.Context, c *client) error {
	conn, err := grpc.Dial("127.0.0.1:8082", grpc.WithInsecure())

	if err != nil {
		return fmt.Errorf("xray: %w", err)
	}

	client := proxymanCommand.NewHandlerServiceClient(conn)

	_, err = client.AlterInbound(ctx, &proxymanCommand.AlterInboundRequest{
		Operation: serial.ToTypedMessage(&proxymanCommand.AddUserOperation{
			User: &protocol.User{
				Account: serial.ToTypedMessage(&vless.Account{
					Id: c.ID,
				}),
				Email: c.Email,
			},
		}),
		Tag: "vless",
	})

	if err != nil {
		return fmt.Errorf("xray: %w", err)
	}

	return nil
}

func deleteXrayUser(ctx context.Context, email string) error {
	conn, err := grpc.Dial("127.0.0.1:8082", grpc.WithInsecure())

	if err != nil {
		return fmt.Errorf("xray: %w", err)
	}

	client := proxymanCommand.NewHandlerServiceClient(conn)

	_, err = client.AlterInbound(ctx, &proxymanCommand.AlterInboundRequest{
		Operation: serial.ToTypedMessage(&proxymanCommand.RemoveUserOperation{
			Email: email,
		}),
		Tag: "vless",
	})

	if err != nil {
		return fmt.Errorf("xray: %w", err)
	}

	return nil
}

func allXrayOnline(ctx context.Context) ([]string, error) {
	conn, err := grpc.Dial("127.0.0.1:8082", grpc.WithInsecure())

	if err != nil {
		return nil, fmt.Errorf("xray: %w", err)
	}

	client := statsCommand.NewStatsServiceClient(conn)

	resp, err := client.GetAllOnlineUsers(ctx, &statsCommand.GetAllOnlineUsersRequest{})

	if err != nil {
		return nil, fmt.Errorf("xray: %w", err)
	}

	emails := []string{}

	for _, user := range resp.Users {
		s := strings.Split(user, ">>>")

		emails = append(emails, s[1])
	}

	return emails, nil
}

func allXrayStats(ctx context.Context) (map[string]stat, error) {
	conn, err := grpc.Dial("127.0.0.1:8082", grpc.WithInsecure())

	if err != nil {
		return nil, fmt.Errorf("xray: %w", err)
	}

	client := statsCommand.NewStatsServiceClient(conn)

	resp, err := client.QueryStats(ctx, &statsCommand.QueryStatsRequest{
		Pattern: "",
		Reset_:  true,
	})

	if err != nil {
		return nil, fmt.Errorf("xray: %w", err)
	}

	stats := map[string]stat{}

	for _, s := range resp.GetStat() {
		components := strings.Split(s.Name, ">>>")

		email := components[1]
		traffic := components[3]

		v, ok := stats[email]

		if !ok {
			v = stat{}
		}

		switch {
		case traffic == "downlink":
			v.Down = s.Value
		case traffic == "uplink":
			v.Up = s.Value
		}

		stats[email] = v
	}

	return stats, nil
}

func vlessLink(domain, id string) (string, error) {
	v := url.Values{
		"alpn":       {"h3"},
		"encryption": {"none"},
		"path":       {"/vless"},
		"security":   {"tls"},
		"sni":        {domain},
		"type":       {"xhttp"},
	}

	u := &url.URL{
		Scheme:   "vless",
		User:     url.User(id),
		Host:     fmt.Sprintf("%s:443", domain),
		Fragment: domain,
		RawQuery: v.Encode(),
	}

	return u.String(), nil
}
