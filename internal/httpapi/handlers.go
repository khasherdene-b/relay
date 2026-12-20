package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/platform/telemetry"
)

type handlers struct {
	store       Store
	allowFaults bool
}

// create accepts a job. The optional Idempotency-Key header (a UUID) becomes
// the job ID, so a client that retries a POST after a timeout gets the same
// job back instead of a second one.
func (h *handlers) create(c *gin.Context) {
	id := uuid.New()
	if key := c.GetHeader("Idempotency-Key"); key != "" {
		parsed, err := uuid.Parse(key)
		if err != nil {
			problem(c, http.StatusBadRequest, "Idempotency-Key must be a UUID")
			return
		}
		id = parsed
	}
	var in jobs.NewJob
	if err := c.ShouldBindJSON(&in); err != nil {
		problem(c, http.StatusBadRequest, "body must be JSON: {account, amount_cents, simulate_lost_ack?}")
		return
	}
	if in.SimulateLostAck && !h.allowFaults {
		problem(c, http.StatusUnprocessableEntity, "simulate_lost_ack is disabled on this server")
		return
	}

	job, created, err := h.store.Create(c.Request.Context(), id, in)
	switch {
	case errors.Is(err, jobs.ErrInvalid):
		problem(c, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, jobs.ErrKeyReused):
		problem(c, http.StatusConflict, err.Error())
	case err != nil:
		internal(c, err, "could not save the job")
	case created:
		telemetry.JobsCreated.Inc()
		c.Header("Location", "/v1/jobs/"+job.ID.String())
		c.JSON(http.StatusAccepted, job)
	default:
		c.JSON(http.StatusOK, job)
	}
}

func (h *handlers) recent(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "25"))
	if err != nil || limit < 1 || limit > 100 {
		problem(c, http.StatusBadRequest, "limit must be 1-100")
		return
	}
	list, err := h.store.Recent(c.Request.Context(), limit)
	if err != nil {
		internal(c, err, "could not list jobs")
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *handlers) get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		problem(c, http.StatusBadRequest, "job id must be a UUID")
		return
	}
	job, err := h.store.Get(c.Request.Context(), id)
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		problem(c, http.StatusNotFound, "job not found")
	case err != nil:
		internal(c, err, "could not read the job")
	default:
		c.JSON(http.StatusOK, job)
	}
}

func (h *handlers) total(c *gin.Context) {
	t, err := h.store.AccountTotal(c.Request.Context(), c.Param("account"))
	if err != nil {
		internal(c, err, "could not read the total")
		return
	}
	c.JSON(http.StatusOK, t)
}

func (h *handlers) stats(c *gin.Context) {
	s, err := h.store.Stats(c.Request.Context())
	if err != nil {
		internal(c, err, "could not read stats")
		return
	}
	c.JSON(http.StatusOK, s)
}

// serverConfig tells a UI which optional controls this server accepts.
type serverConfig struct {
	FaultInjection bool `json:"fault_injection"`
}

func (h *handlers) config(c *gin.Context) {
	c.JSON(http.StatusOK, serverConfig{FaultInjection: h.allowFaults})
}
