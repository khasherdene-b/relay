package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// rateLimit gives each client (API key, or IP without auth) its own token
// bucket and answers 429 with Retry-After when it is empty. Idle buckets are
// dropped so the map cannot grow without bound.
func rateLimit(perSecond float64, burst int) gin.HandlerFunc {
	l := &limiters{perSecond: rate.Limit(perSecond), burst: burst, clients: map[string]*client{}}
	return func(c *gin.Context) {
		id := c.GetString(clientKey)
		r := l.get(id).Reserve()
		if delay := r.Delay(); delay > 0 {
			r.Cancel()
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(delay.Seconds()))))
			problem(c, http.StatusTooManyRequests, "rate limit exceeded, retry later")
		}
	}
}

type client struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type limiters struct {
	mu        sync.Mutex
	perSecond rate.Limit
	burst     int
	clients   map[string]*client
	lastSweep time.Time
}

func (l *limiters) get(id string) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.lastSweep) > time.Minute {
		for k, c := range l.clients {
			if now.Sub(c.lastSeen) > 10*time.Minute {
				delete(l.clients, k)
			}
		}
		l.lastSweep = now
	}
	c, ok := l.clients[id]
	if !ok {
		c = &client{limiter: rate.NewLimiter(l.perSecond, l.burst)}
		l.clients[id] = c
	}
	c.lastSeen = now
	return c.limiter
}
