package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"groupguard/internal/ai"
	"groupguard/internal/bot"
	"groupguard/internal/config"
	"groupguard/internal/media"
	"groupguard/internal/ocr"
	"groupguard/internal/qq"
	"groupguard/internal/qrconnect"
	"groupguard/internal/rules"
	"groupguard/internal/store"
	"groupguard/internal/web"
)

func main() {
	configPath := flag.String("config", "config.yaml", "配置文件路径")
	hashPassword := flag.String("hash-password", "", "把给定明文密码转换为 bcrypt 哈希后退出")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if *hashPassword != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(*hashPassword), bcrypt.DefaultCost)
		if err != nil {
			logger.Error("生成密码哈希失败（密码需不超过 72 字节）", "err", err)
			os.Exit(1)
		}
		fmt.Println(string(hash))
		return
	}

	cfg, err := config.Load(*configPath, true)
	if err != nil {
		logger.Error("加载配置失败", "err", err)
		os.Exit(1)
	}

	generated, err := config.EnsureAdminPassword(cfg.Path, &cfg)
	if err != nil {
		logger.Error("初始化管理员密码失败", "err", err)
		os.Exit(1)
	}
	if generated != "" {
		logger.Info("已生成随机管理员密码，请查看 config.yaml 的 admin.password 字段")
	}
	logger.Info("管理后台登录已启用", "username", cfg.Admin.Username)

	st, err := store.Open(cfg.Database)
	if err != nil {
		logger.Error("打开数据库失败", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	engine := rules.New()
	if err := st.SeedDefaultRules(); err != nil {
		logger.Warn("初始化内置敏感词失败", "err", err)
	}
	if list, err := st.ListRules(); err != nil {
		logger.Error("读取规则失败", "err", err)
	} else if err := engine.Reload(list); err != nil {
		logger.Error("加载规则失败", "err", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.QQBot.AppID == "" || cfg.QQBot.AppSecret == "" {
		logger.Warn("尚未绑定 QQ 机器人，可在管理后台扫码绑定，或填写 qq_bot.app_id / app_secret 后重启")
	}

	api := qq.NewClient(cfg.QQBot.AppID, cfg.QQBot.AppSecret, logger)
	handler := bot.NewHandler(st, engine, api, logger)
	aiManager := ai.NewManager(logger)
	if settings, err := st.GetSettings(); err != nil {
		logger.Warn("读取 AI 审核配置失败", "err", err)
	} else if settings.AIAPIKey != "" {
		cfg := aiConfigFor(settings)
		aiManager.Update(cfg)
		logger.Info("AI 广告审核已配置（按群开关生效）", "model", settings.AIModel,
			"vision_model", settings.AIVisionModel, "vision", settings.AIVisionEnabled,
			"custom_headers", len(settings.AIHeaders))
	}
	handler.EnableAI(aiManager)
	if cfg.ImageMod.Enabled {
		recognizer := ocr.New(cfg.ImageMod.TesseractPath, cfg.ImageMod.Languages,
			time.Duration(cfg.ImageMod.TimeoutSeconds)*time.Second, cfg.ImageMod.MaxMB)
		if recognizer.Available(context.Background()) {
			handler.EnableImageOCR(recognizer, cfg.ImageMod)
			logger.Info("图片广告识别已启用", "languages", cfg.ImageMod.Languages, "action", cfg.ImageMod.Action)
		} else {
			logger.Warn("未找到 tesseract，图片广告识别已跳过（文字消息不受影响）")
		}
	}
	frameExtractor := media.NewFrameExtractor(cfg.VideoMod.FfmpegPath,
		time.Duration(cfg.VideoMod.TimeoutSeconds)*time.Second, cfg.VideoMod.MaxMB)
	if frameExtractor.Available(ctx) {
		handler.EnableVideoFrames(frameExtractor)
		logger.Info("视频首帧检测已启用", "ffmpeg", cfg.VideoMod.FfmpegPath,
			"max_mb", cfg.VideoMod.MaxMB, "timeout_seconds", cfg.VideoMod.TimeoutSeconds)
	} else {
		logger.Warn("未找到 ffmpeg，视频首帧检测已跳过（禁止视频开关仍可用）")
	}
	api.OnGroupMessage(handler.HandleGroupMessage)
	api.OnGroupAdded(handler.HandleGroupAdded)
	api.OnGroupRemoved(handler.HandleGroupRemoved)
	go api.Run(ctx)

	server := web.New(st, engine, api, cfg, logger)
	server.EnableQRBind(qrconnect.New(cfg.QRBind.NodePath, cfg.QRBind.ScriptPath, logger))
	server.EnableAI(aiManager)
	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		logger.Info("管理后台已启动", "addr", cfg.Listen)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP 服务异常退出", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("正在退出…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}

// aiConfigFor 把数据库设置转换为 AI 客户端配置。
func aiConfigFor(st store.Settings) ai.Config {
	headers := make(map[string]string, len(st.AIHeaders))
	for _, h := range st.AIHeaders {
		if h.Name != "" {
			headers[h.Name] = h.Value
		}
	}
	return ai.Config{
		Enabled:           true,
		BaseURL:           st.AIBaseURL,
		APIKey:            st.AIAPIKey,
		Model:             st.AIModel,
		Timeout:           time.Duration(st.AITimeout) * time.Second,
		MinLength:         st.AIMinLength,
		MinConfidence:     st.AIMinConfidence,
		DailyLimit:        st.AIDailyLimit,
		VisionEnabled:     st.AIVisionEnabled,
		VisionModel:       st.AIVisionModel,
		VisionDetail:      st.AIVisionDetail,
		MaxImageMB:        st.AIMaxImageMB,
		ImageModel:        st.AIImageModel,
		ImageBaseURL:      st.AIImageBaseURL,
		ImageAPIKey:       st.AIImageAPIKey,
		ImageSize:         st.AIImageSize,
		ImageTimeout:      time.Duration(st.AIImageTimeoutSeconds) * time.Second,
		ChatDailyLimit:    st.AIChatDailyLimit,
		ChatMaxReplyChars: st.AIChatMaxReplyChars,
		ChatMaxInputChars: st.AIChatMaxInputChars,
		Headers:           headers,
	}
}
