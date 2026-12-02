package server

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"peerlearn/backend/internal/config"
	"peerlearn/backend/internal/database"
	"peerlearn/backend/internal/domain"
	"peerlearn/backend/internal/handler"
	"peerlearn/backend/internal/mailer"
	"peerlearn/backend/internal/middleware"
	"peerlearn/backend/internal/repository"
	"peerlearn/backend/internal/service"
)

type Options struct {
	RunMigrations bool
}

// SanitizeInitError strips PostgreSQL URIs or credentials before surfacing startup errors.
func SanitizeInitError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "postgres") ||
		strings.Contains(lower, "parse database config") ||
		strings.Contains(lower, "connection pool") ||
		strings.Contains(lower, "neon") {
		return "failed to connect to PostgreSQL (verify DATABASE_URL and sslmode=require)"
	}
	return msg
}

// NewDiagnosticApp serves a sanitized HTTP 500 JSON payload when serverless initialization fails.
func NewDiagnosticApp(initErr error) *fiber.App {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	msg := "Server configuration is incomplete: " + SanitizeInitError(initErr)
	app.All("/*", func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusInternalServerError).JSON(domain.FailureResponse(
			"SERVER_CONFIG_ERROR",
			msg,
			nil,
		))
	})
	return app
}

// NewApp wires dependencies, middleware, and all HTTP routes for both long-lived servers and serverless functions.
func NewApp(cfg *config.Config, opts Options) (*fiber.App, *database.DB, error) {
	if cfg == nil {
		return nil, nil, fmt.Errorf("config must not be nil")
	}
	if cfg.DatabaseURL == "" {
		return nil, nil, fmt.Errorf("DATABASE_URL is not configured")
	}

	db, err := database.ConnectPostgres(cfg.DatabaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("database connection failed: %w", err)
	}

	if opts.RunMigrations {
		if err := db.RunEmbeddedMigrations(); err != nil {
			log.Printf("[Warning] Migration execution note: %v", err)
		}
	}

	app := fiber.New(fiber.Config{
		AppName:               "PeerLearn Community API v1",
		DisableStartupMessage: false,
		ProxyHeader:           fiber.HeaderXForwardedFor,
		BodyLimit:             4 * 1024 * 1024,
		ReadTimeout:           10 * time.Second,
		WriteTimeout:          15 * time.Second,
		IdleTimeout:           60 * time.Second,
	})

	app.Use(middleware.SetupCORS(cfg.AllowedOrigins))
	app.Use(middleware.SecurityHeaders())
	app.Use(middleware.RequestLogger())

	// Repositories
	healthRepo := repository.NewHealthRepository(db.Pool)
	userRepo := repository.NewUserRepository(db.Pool)
	skillRepo := repository.NewSkillRepository(db.Pool)
	groupRepo := repository.NewGroupRepository(db.Pool)
	membershipRepo := repository.NewMembershipRepository(db.Pool)
	feedbackRepo := repository.NewFeedbackRepository(db.Pool)
	reportRepo := repository.NewReportRepository(db.Pool)
	messageRepo := repository.NewMessageRepository(db.Pool)
	supportRepo := repository.NewSupportRepository(db.Pool)
	notificationRepo := repository.NewNotificationRepository(db.Pool)
	coHostRepo := repository.NewGroupCoHostRepository(db.Pool)
	materialRepo := repository.NewGroupMaterialRepository(db.Pool)
	studyRequestRepo := repository.NewStudyRequestRepository(db.Pool)
	authTokenRepo := repository.NewAuthTokenRepository(db.Pool)
	appMailer := mailer.NewMailer(cfg)

	// Services
	healthService := service.NewHealthService(healthRepo)
	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	if updater, ok := userRepo.(repository.UserAuthUpdater); ok {
		authService.SetTokenDeps(authTokenRepo, updater, appMailer, cfg.AppEnv, cfg.AppBaseURL)
	}
	userService := service.NewUserService(userRepo, skillRepo, groupRepo, membershipRepo)
	groupService := service.NewGroupServiceWithDeps(groupRepo, userRepo, membershipRepo)
	membershipService := service.NewMembershipService(membershipRepo, groupRepo, feedbackRepo, userRepo)
	engagementService := service.NewEngagementService(feedbackRepo, reportRepo, groupRepo, userRepo, membershipRepo)
	messageService := service.NewMessageService(messageRepo, groupRepo, membershipRepo)
	supportService := service.NewSupportService(supportRepo, userRepo)
	notificationService := service.NewNotificationService(notificationRepo)
	studyRequestService := service.NewStudyRequestService(studyRequestRepo, userRepo)

	groupService.SetNotifier(notificationService)
	groupService.SetCoHostRepo(coHostRepo)
	groupService.SetMaterialRepo(materialRepo)
	groupService.SetStudyRequestFulfiller(studyRequestService)
	membershipService.SetNotifier(notificationService)
	membershipService.SetCoHostRepo(coHostRepo)
	messageService.SetCoHostRepo(coHostRepo)
	userService.SetCoHostRepo(coHostRepo)
	supportService.SetNotifier(notificationService)
	studyRequestService.SetNotifier(notificationService)

	// Handlers
	healthHandler := handler.NewHealthHandler(healthService)
	authHandler := handler.NewAuthHandler(authService)
	userHandler := handler.NewUserHandler(userService)
	groupHandler := handler.NewGroupHandler(groupService)
	membershipHandler := handler.NewMembershipHandler(membershipService)
	engagementHandler := handler.NewEngagementHandler(engagementService)
	messageHandler := handler.NewMessageHandler(messageService)
	supportHandler := handler.NewSupportHandler(supportService)
	notificationHandler := handler.NewNotificationHandler(notificationService)
	studyRequestHandler := handler.NewStudyRequestHandler(studyRequestService)

	jwtAuth := middleware.JWTMiddleware(cfg.JWTSecret)
	optionalJWT := middleware.OptionalJWTMiddleware(cfg.JWTSecret)

	app.Get("/", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"success": true,
			"message": "PeerLearn UIN SGD API v1",
			"health":  "/api/v1/health",
		})
	})

	// Routing
	api := app.Group("/api/v1", middleware.APIRateLimiter())
	api.Get("/health", healthHandler.Check)
	api.Get("/skills", userHandler.GetSkills)
	api.Get("/users/:id/profile", userHandler.GetPublicProfile)
	api.Get("/users/:id/public", userHandler.GetPublicProfile)
	api.Get("/skpi/:id/verify", userHandler.VerifySKPI)

	// Auth Endpoints
	auth := api.Group("/auth", middleware.AuthRateLimiter())
	auth.Post("/register", authHandler.Register)
	auth.Post("/login", authHandler.Login)
	auth.Post("/forgot-password", authHandler.ForgotPassword)
	auth.Post("/reset-password", authHandler.ResetPassword)
	auth.Post("/verify-email/request", jwtAuth, authHandler.RequestEmailVerification)
	auth.Post("/verify-email/confirm", jwtAuth, authHandler.ConfirmEmailVerification)
	auth.Get("/me", jwtAuth, authHandler.Me)

	// User Profile & Search
	users := api.Group("/users", jwtAuth)
	users.Get("/search", userHandler.SearchUsers)
	users.Put("/profile", userHandler.UpdateProfile)
	users.Post("/skills", userHandler.SetSkills)
	users.Post("/skills/custom", userHandler.AddCustomSkill)

	// Public Group Exploration & Smart Recommendations
	api.Get("/groups/recommendations", jwtAuth, groupHandler.GetRecommendations)
	api.Post("/groups/resolve-map-link", jwtAuth, groupHandler.ResolveMapLink)
	api.Get("/groups", optionalJWT, groupHandler.List)
	api.Get("/groups/:id", optionalJWT, groupHandler.GetByID)
	api.Get("/groups/:id/members", optionalJWT, membershipHandler.GetMembers)
	api.Get("/groups/:id/feedbacks", engagementHandler.GetFeedbacks)

	// Study Request Board
	api.Get("/study-requests", optionalJWT, studyRequestHandler.List)
	api.Post("/study-requests", jwtAuth, studyRequestHandler.Create)
	api.Post("/study-requests/:id/vote", jwtAuth, studyRequestHandler.ToggleVote)

	// Protected Group Actions
	protectedGroups := api.Group("/groups", jwtAuth)
	protectedGroups.Post("/", groupHandler.Create)
	protectedGroups.Put("/:id", groupHandler.Update)
	protectedGroups.Patch("/:id/status", groupHandler.UpdateStatus)
	protectedGroups.Post("/:id/cohosts", groupHandler.AddCoHost)
	protectedGroups.Delete("/:id/cohosts/:userId", groupHandler.RemoveCoHost)
	protectedGroups.Get("/:id/materials", groupHandler.ListMaterials)
	protectedGroups.Post("/:id/materials", groupHandler.AddMaterial)
	protectedGroups.Delete("/:id/materials/:materialId", groupHandler.DeleteMaterial)
	protectedGroups.Post("/:id/join", membershipHandler.Join)
	protectedGroups.Post("/:id/feedback", engagementHandler.CreateFeedback)
	protectedGroups.Get("/:id/messages", messageHandler.GetMessages)
	protectedGroups.Post("/:id/messages", messageHandler.SendMessage)
	protectedGroups.Post("/:id/messages/:messageId/reactions", messageHandler.ToggleReaction)
	protectedGroups.Post("/:id/messages/:messageId/pin", messageHandler.TogglePin)

	// Protected Memberships & Sessions
	api.Patch("/memberships/:id/status", jwtAuth, membershipHandler.UpdateStatus)
	api.Get("/my-sessions", jwtAuth, membershipHandler.GetMySessions)

	// Student Support Chat (Shared Admin Helpdesk)
	support := api.Group("/support", jwtAuth)
	support.Get("/my-thread", supportHandler.GetMyThread)
	support.Post("/messages", supportHandler.SendStudentMessage)

	// In-App Notifications
	notifications := api.Group("/notifications", jwtAuth)
	notifications.Get("/", notificationHandler.List)
	notifications.Patch("/read-all", notificationHandler.MarkAllRead)
	notifications.Patch("/:id/read", notificationHandler.MarkRead)

	// Community Safety, Approvals & Shared Admin Inbox
	api.Post("/reports", jwtAuth, engagementHandler.CreateReport)
	admin := api.Group("/admin", jwtAuth, middleware.RequireRole(domain.RoleAdmin))
	admin.Get("/groups", groupHandler.AdminList)
	admin.Patch("/groups/:id/review", groupHandler.AdminReview)
	admin.Get("/reports", engagementHandler.ListReports)
	admin.Get("/moderation/reports", engagementHandler.ListReports)
	admin.Patch("/reports/:id", engagementHandler.ResolveReport)
	admin.Patch("/users/:id/moderation", engagementHandler.ModerateUser)
	admin.Get("/support/threads", supportHandler.AdminListThreads)
	admin.Get("/support/threads/:id/messages", supportHandler.AdminGetThreadMessages)
	admin.Post("/support/threads/:id/messages", supportHandler.AdminReplyMessage)
	admin.Patch("/support/threads/:id/status", supportHandler.AdminUpdateThreadStatus)

	return app, db, nil
}
