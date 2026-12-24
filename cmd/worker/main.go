//go:build localchannel

package main

import (
	"chnhcm.local/chnhcm/internal/bootstrap"
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"os"
	"time"
)

func receive() bool {
	if len(os.Args) != 1 || os.Getenv("CHNHCM_CHANNEL") != "LOCAL_TEST" || os.Getenv("CHNHCM_TEMPORARY") != "true" {
		return false
	}
	instance := os.Getenv("CHNHCM_INSTANCE_ID")
	dsn := os.Getenv("CHNHCM_ADMIN_DATABASE_URL")
	if instance == "" || dsn == "" {
		return false
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil || cfg.ConnConfig.Host != "127.0.0.1" || cfg.ConnConfig.Database != "chnhcm" || len(cfg.ConnConfig.Fallbacks) != 0 {
		return false
	}
	directory, err := os.ReadFile(os.Getenv("CHNHCM_CHANNEL_DIRECTORY"))
	if err != nil {
		return false
	}
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return false
	}
	defer pool.Close()
	return bootstrap.ReceiveLocalStatement(ctx, pool, instance, directory, raw) == nil
}

func main() {
	if !receive() {
		fmt.Fprintln(os.Stderr, "本地渠道未受理原件")
		os.Exit(1)
	}
	fmt.Println("本地渠道原件已核对")
}
