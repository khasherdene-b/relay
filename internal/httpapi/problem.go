package httpapi

import (
	"net/http"

	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"
)

// problem writes an RFC 9457 problem body. The request ID is included so a
// client can quote it in a support request and it can be found in the logs.
func problem(c *gin.Context, status int, detail string) {
	c.Header("Content-Type", "application/problem+json")
	c.AbortWithStatusJSON(status, gin.H{
		"title": http.StatusText(status), "status": status, "detail": detail,
		"request_id": requestid.Get(c),
	})
}

// internal logs err (via observe) and answers 500 without leaking it.
func internal(c *gin.Context, err error, detail string) {
	_ = c.Error(err)
	problem(c, http.StatusInternalServerError, detail)
}
