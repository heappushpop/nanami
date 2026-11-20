package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"text/template"
)

func initCaddy(ctx context.Context, s *server) error {
	tmpl, err := template.ParseFS(tmpls, "tmpls/Caddyfile.tmpl")

	if err != nil {
		return fmt.Errorf("caddy: %w", err)
	}

	var b bytes.Buffer

	config, err := s.configModel.get(ctx)

	if err != nil {
		return fmt.Errorf("caddy: %w", err)
	}

	if err := tmpl.Execute(&b, config.Domain); err != nil {
		return fmt.Errorf("caddy: %w", err)
	}

	resp, err := http.Post("http://127.0.0.1:2019/load", "text/caddyfile", &b)

	if err != nil {
		return fmt.Errorf("caddy: %w", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return errors.New("caddy load failed")
	}

	return nil
}
