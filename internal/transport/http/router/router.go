// Package router assembles the HTTP routes and the middleware chain.
package router

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	swaggerfiles "github.com/swaggo/files"
	ginswagger "github.com/swaggo/gin-swagger"

	"github.com/myopaingthu/hospital-middleware/internal/config"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/dto"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/handler"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/middleware"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"

	_ "github.com/myopaingthu/hospital-middleware/docs" // registers the generated OpenAPI spec
)

// Deps are the collaborators the router wires together.
type Deps struct {
	Config      config.Config
	Logger      *slog.Logger
	TokenParser middleware.TokenParser
	Staff       *handler.Staff
	Patient     *handler.Patient
	Health      *handler.Health
}

// trustedProxyCIDRs are the networks nginx may sit in. Restricting them stops a
// client from spoofing its own address through X-Forwarded-For.
var trustedProxyCIDRs = []string{"127.0.0.1/32", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}

// New builds the fully configured gin engine.
func New(deps Deps) (*gin.Engine, error) {
	if deps.Config.App.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	dto.UseJSONFieldNames()

	engine := gin.New()

	if err := engine.SetTrustedProxies(trustedProxyCIDRs); err != nil {
		return nil, err
	}

	engine.Use(
		middleware.RequestID(),
		middleware.Logger(deps.Logger),
		middleware.Recovery(deps.Logger),
	)

	engine.NoRoute(func(c *gin.Context) {
		response.FailWith(c, http.StatusNotFound, response.CodeNotFound, "route not found", nil)
	})

	engine.GET("/healthz", deps.Health.Live)
	engine.GET("/readyz", deps.Health.Ready)
	engine.GET("/swagger/*any", ginswagger.WrapHandler(swaggerfiles.Handler))

	staff := engine.Group("/staff")
	staff.POST("/create", deps.Staff.Create)
	staff.POST("/login", deps.Staff.Login)

	// Everything below requires a login, and every handler in the group derives its
	// hospital from the verified token.
	patients := engine.Group("/patient")
	patients.Use(middleware.Auth(deps.TokenParser))
	patients.GET("/search", deps.Patient.SearchByQuery)
	patients.POST("/search", deps.Patient.Search)
	patients.GET("/his/:id", deps.Patient.SyncFromHIS)

	return engine, nil
}
