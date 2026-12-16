package api

import (
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// Downloads maps public URL slugs to S3 object keys.
// Add entries here to make files available at /downloads/<slug>
var Downloads = map[string]string{
	"thecow": "THE_COW-jface.pdf",
}

const (
	presignTTL        = 2 * time.Minute
	rlMaxEntries      = 1024
	rlRefillPerSecond = 0.5 // 1 request every 2 seconds, sustained
	rlBurst           = 5
)

var (
	rlMu       sync.Mutex
	rlLimiters = make(map[string]*rate.Limiter)
)

func limiterFor(ip string) *rate.Limiter {
	rlMu.Lock()
	defer rlMu.Unlock()
	if l, ok := rlLimiters[ip]; ok {
		return l
	}
	if len(rlLimiters) >= rlMaxEntries {
		rlLimiters = make(map[string]*rate.Limiter, rlMaxEntries)
	}
	l := rate.NewLimiter(rate.Limit(rlRefillPerSecond), rlBurst)
	rlLimiters[ip] = l
	return l
}

// DownloadRateLimit throttles /downloads traffic per client IP to cap the
// rate of S3 presign calls (which cost money per invocation and per egress).
func DownloadRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !limiterFor(c.ClientIP()).Allow() {
			c.AbortWithStatus(http.StatusTooManyRequests)
			return
		}
		c.Next()
	}
}

func GetDownload(c *gin.Context) {
	ctx := c.Request.Context()

	slug := strings.TrimPrefix(c.Param("filepath"), "/")
	if slug == "" {
		c.Status(http.StatusNotFound)
		return
	}

	s3Key, ok := Downloads[slug]
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}

	bucket := os.Getenv("DOWNLOADS_BUCKET")
	if bucket == "" {
		log.Printf("download: DOWNLOADS_BUCKET not set")
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}

	awsCfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		log.Printf("download: load aws config: %v", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	log.Printf("download: slug=%q ip=%q referrer=%q", slug, c.ClientIP(), c.GetHeader("Referer"))

	presigner := s3.NewPresignClient(s3.NewFromConfig(awsCfg))
	req, err := presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: &bucket,
		Key:    &s3Key,
	}, s3.WithPresignExpires(presignTTL))
	if err != nil {
		log.Printf("download: presign: %v (bucket=%s key=%s)", err, bucket, s3Key)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.Redirect(http.StatusTemporaryRedirect, req.URL)
}
