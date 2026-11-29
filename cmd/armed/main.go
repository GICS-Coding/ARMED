// Command armed 是 ARMED 的单二进制入口。
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/bootstrap"
	"github.com/GICS-Coding/armed/internal/buildinfo"
	"github.com/GICS-Coding/armed/internal/config"
	"github.com/GICS-Coding/armed/internal/database"
	"github.com/GICS-Coding/armed/internal/httpx"
	"github.com/GICS-Coding/armed/internal/logging"
	"github.com/GICS-Coding/armed/internal/media"
	"github.com/GICS-Coding/armed/internal/migrations"
	"github.com/GICS-Coding/armed/internal/router"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "armed:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := "serve"
	if len(args) > 0 {
		command = args[0]
		args = args[1:]
	}
	switch command {
	case "serve":
		return runServe()
	case "migrate":
		return runMigrate(args)
	case "version", "-v", "--version":
		fmt.Println(buildinfo.String())
		return nil
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		return fmt.Errorf("未知子命令 %q（可用：serve / migrate / version）", command)
	}
}

func runServe() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(cfg)
	log.Info("ARMED 启动中", "version", buildinfo.Version, "env", cfg.Env)

	ctx := context.Background()
	db, err := database.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := database.Close(db); cerr != nil {
			log.Warn("关闭数据库连接失败", "err", cerr)
		}
	}()

	if cfg.AutoMigrate {
		if err := migrations.Up(cfg.DatabaseURL); err != nil {
			return fmt.Errorf("自动迁移失败：%w", err)
		}
		log.Info("自动迁移已完成")
	}

	if err := bootstrap.EnsureAdmin(ctx, db, log, cfg); err != nil {
		return err
	}

	store, err := media.NewLocal(cfg.MediaRoot, cfg.MediaURLPrefix)
	if err != nil {
		return err
	}
	log.Info("媒体存储已就绪", "root", store.Root())

	renderer, err := httpx.NewRenderer(cfg.Dev, log)
	if err != nil {
		return err
	}

	authManager := auth.NewManager(cfg.JWTSecret, cfg.JWTTTL)
	engine, err := router.New(router.Deps{
		Config:   cfg,
		DB:       db,
		Log:      log,
		Renderer: renderer,
		Auth:     authManager,
		Media:    store,
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Info("HTTP 服务监听中", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	stopCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErr:
		return fmt.Errorf("HTTP 服务异常退出：%w", err)
	case <-stopCtx.Done():
		log.Info("收到退出信号，开始优雅关闭")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("优雅关闭失败：%w", err)
	}
	log.Info("服务已停止")
	return nil
}

func runMigrate(args []string) error {
	dsn, err := config.LoadDatabaseURL()
	if err != nil {
		return err
	}
	sub := "up"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "up":
		if err := migrations.Up(dsn); err != nil {
			return err
		}
		fmt.Println("迁移已应用（或已是最新版本）")
	case "down":
		steps := 1
		if len(args) > 1 {
			steps, err = strconv.Atoi(args[1])
			if err != nil || steps < 1 {
				return fmt.Errorf("回滚步数必须为正整数")
			}
		}
		if err := migrations.Down(dsn, steps); err != nil {
			return err
		}
		fmt.Printf("已回滚 %d 步迁移\n", steps)
	case "version":
		version, dirty, err := migrations.Version(dsn)
		if err != nil {
			return err
		}
		fmt.Printf("迁移版本：%d（dirty=%t）\n", version, dirty)
	default:
		return fmt.Errorf("未知 migrate 子命令 %q（可用：up / down [n] / version）", sub)
	}
	return nil
}

func printUsage() {
	fmt.Println(`ARMED — 外军单兵装备真兵实拍照档案

用法：
  armed serve              启动 HTTP 服务（默认）
  armed migrate up         执行全部待应用迁移
  armed migrate down [n]   回滚 n 步（默认 1）
  armed migrate version    查看迁移版本
  armed version            输出版本信息

环境变量见 .env.example 与 deploy/armed.env.example。`)
}
