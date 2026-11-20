package main

import (
	"context"
	"encoding/json/v2"
	proxymanCommand "github.com/xtls/xray-core/app/proxyman/command"
	statsCommand "github.com/xtls/xray-core/app/stats/command"
	"github.com/xtls/xray-core/common/protocol"
	"github.com/xtls/xray-core/common/serial"
	"github.com/xtls/xray-core/proxy/vless"
	"google.golang.org/grpc"
	"os"
	"strings"
	"text/template"
)

func initXray(app *app) error {
	tmpl, err := template.ParseFS(tmpls, "tmpls/config.json.tmpl")

	if err != nil {
		return err
	}

	f, err := os.Create("/usr/local/etc/xray/config.json")

	if err != nil {
		return err
	}

	clients, err := app.data.allClients(context.Background())

	if err != nil {
		return err
	}

	b, err := json.Marshal(clients)

	if err != nil {
		return err
	}

	return tmpl.Execute(f, string(b))
}

type xray struct {
	conn *grpc.ClientConn
}

func newXray() (*xray, error) {
	conn, err := grpc.Dial("127.0.0.1:8082", grpc.WithInsecure())

	if err != nil {
		return nil, err
	}

	return &xray{conn: conn}, nil
}

func (xray *xray) addClient(ctx context.Context, client *client) error {
	c := proxymanCommand.NewHandlerServiceClient(xray.conn)

	_, err := c.AlterInbound(ctx, &proxymanCommand.AlterInboundRequest{
		Operation: serial.ToTypedMessage(&proxymanCommand.AddUserOperation{
			User: &protocol.User{
				Account: serial.ToTypedMessage(&vless.Account{
					Id: client.ID,
				}),
				Email: client.Email,
			},
		}),
		Tag: "vless",
	})

	return err
}

func (xray *xray) allClients(ctx context.Context) ([]string, error) {
	c := statsCommand.NewStatsServiceClient(xray.conn)

	resp, err := c.GetAllOnlineUsers(ctx, &statsCommand.GetAllOnlineUsersRequest{})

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

func (xray *xray) allStats(ctx context.Context) (map[string]*stat, error) {
	c := statsCommand.NewStatsServiceClient(xray.conn)

	resp, err := c.QueryStats(ctx, &statsCommand.QueryStatsRequest{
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

		v, ok := stats[email]

		if !ok {
			v = &stat{}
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

func (xray *xray) delClient(ctx context.Context, email string) error {
	c := proxymanCommand.NewHandlerServiceClient(xray.conn)

	_, err := c.AlterInbound(ctx, &proxymanCommand.AlterInboundRequest{
		Operation: serial.ToTypedMessage(&proxymanCommand.RemoveUserOperation{
			Email: email,
		}),
		Tag: "vless",
	})

	return err
}
