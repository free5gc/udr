package sbi

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
)

// Route is the information for every URI.
type Route struct {
	// Name is the name of this Route.
	Name string
	// Method is the string for the HTTP method. ex) GET, POST etc..
	Method string
	// Pattern is the pattern of the URI.
	Pattern string
	// HandlerFunc is the handler function of this route.
	HandlerFunc gin.HandlerFunc
}

type RouteGroup interface {
	AddService(engine *gin.Engine) *gin.RouterGroup
}

func AddService(group *gin.RouterGroup, routes []Route) {
	for _, route := range routes {
		switch route.Method {
		case "GET":
			group.GET(route.Pattern, route.HandlerFunc)
		case "PATCH":
			group.PATCH(route.Pattern, writeContext, route.HandlerFunc)
		case "POST":
			group.POST(route.Pattern, writeContext, route.HandlerFunc)
		case "PUT":
			group.PUT(route.Pattern, writeContext, route.HandlerFunc)
		case "DELETE":
			group.DELETE(route.Pattern, writeContext, route.HandlerFunc)
		}
	}
}

// A client can leave while COMMIT is being acknowledged. Allow the handler
// to read back the write and start notifications, but bound pool occupancy.
func writeContext(c *gin.Context) {
	client := c.Request.Context()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(client), 30*time.Second)
	defer cancel()
	stop := context.AfterFunc(client, func() {
		select {
		case <-time.After(5 * time.Second):
			cancel()
		case <-ctx.Done():
		}
	})
	defer stop()
	c.Request = c.Request.WithContext(ctx)
	c.Next()
}
