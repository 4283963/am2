package main

import (
	"flag"

	"github.com/gin-gonic/gin"
	"waybill-renderer/pkg/cache"
	"waybill-renderer/pkg/common"
	"waybill-renderer/pkg/renderer"
)

var configPath = flag.String("config", "configs/config.yaml", "path to config file")

func main() {
	flag.Parse()

	common.InitLogger()

	config, err := common.LoadConfig(*configPath)
	if err != nil {
		common.ErrorLogger.Fatalf("Failed to load config: %v", err)
	}

	if config.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	cacheManager := cache.NewCacheManager(
		config.Redis.Addr,
		config.Redis.Password,
		config.Redis.DB,
		config.Cache.TTLSeconds,
		config.Cache.Enabled,
	)

	if err := cacheManager.Ping(); err != nil {
		common.ErrorLogger.Fatalf("Failed to connect to Redis: %v", err)
	}
	common.InfoLogger.Println("Connected to Redis successfully")

	renderService := renderer.NewRenderService(config.Template.BasePath, cacheManager)

	handler := NewWaybillHandler(renderService)

	r := gin.Default()

	handler.RegisterRoutes(r)

	common.InfoLogger.Printf("Waybill Renderer service starting on port %s", config.Server.Port)
	common.InfoLogger.Printf("Cache enabled: %v", config.Cache.Enabled)
	common.InfoLogger.Printf("Template path: %s", config.Template.BasePath)

	if err := r.Run(":" + config.Server.Port); err != nil {
		common.ErrorLogger.Fatalf("Failed to start server: %v", err)
	}
}
