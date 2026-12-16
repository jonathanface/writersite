package main

import (
	"jonathanface/api"
	"jonathanface/models"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
)

const (
	uiDirectory = "ui"
	apiPath     = "/api"
)

func securityHeaders() gin.HandlerFunc {
	csp := strings.Join([]string{
		"default-src 'self'",
		"script-src 'self' 'unsafe-inline'",
		"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
		"font-src https://fonts.gstatic.com",
		"img-src 'self' data:",
		"connect-src 'self'",
		"object-src 'none'",
		"base-uri 'self'",
		"frame-ancestors 'none'",
		"form-action 'self'",
	}, "; ")
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
		h.Set("Content-Security-Policy", csp)
		c.Next()
	}
}

// staticFiles serves regular files from root as middleware, letting the request
// fall through to the next handler when the file is missing or a directory.
// Replaces the archived github.com/gin-gonic/contrib/static.
func staticFiles(root string) gin.HandlerFunc {
	fs := http.Dir(root)
	fileserver := http.FileServer(fs)
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		if p == "" || p == "/" {
			return
		}
		f, err := fs.Open(p)
		if err != nil {
			return
		}
		defer f.Close()
		stat, err := f.Stat()
		if err != nil || stat.IsDir() {
			return
		}
		fileserver.ServeHTTP(c.Writer, c.Request)
		c.Abort()
	}
}

func buildRouter(newsHandler gin.HandlerFunc, booksHandler gin.HandlerFunc) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), securityHeaders())

	if proxies := os.Getenv("TRUSTED_PROXIES"); proxies != "" {
		_ = r.SetTrustedProxies(strings.Split(proxies, ","))
	} else {
		_ = r.SetTrustedProxies(nil)
	}

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, nil)
	})
	r.GET(apiPath+"/news", newsHandler)
	r.GET(apiPath+"/books", booksHandler)

	r.GET("/downloads/*filepath", api.DownloadRateLimit(), api.GetDownload)

	for slug := range api.Downloads {
		s := slug
		r.GET("/"+s, func(c *gin.Context) {
			c.Redirect(http.StatusMovedPermanently, "/downloads/"+s)
		})
	}

	r.Use(staticFiles(uiDirectory))
	r.NoRoute(func(c *gin.Context) {
		// Unknown paths that look like files (have an extension in the final segment)
		// should 404 rather than silently returning the SPA shell.
		if strings.Contains(filepath.Base(c.Request.URL.Path), ".") {
			c.Status(http.StatusNotFound)
			return
		}
		c.File(filepath.Join(uiDirectory, "index.html"))
	})
	return r
}

func main() {
	currentMode := models.AppMode(strings.ToLower(os.Getenv("MODE")))
	if currentMode != models.ModeProduction && currentMode != models.ModeStaging {
		if err := godotenv.Load(); err != nil {
			log.Println("warning: .env not loaded:", err)
		}
	}

	r := buildRouter(api.GetNews, api.GetBooks)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8443"
	}
	addr := port
	if !strings.HasPrefix(port, ":") {
		addr = ":" + port
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
