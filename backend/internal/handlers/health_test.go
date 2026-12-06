package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type healthStub struct {
	err error
}

func (s healthStub) Ping(ctx context.Context) error {
	if _, ok := ctx.Deadline(); !ok {
		return errors.New("missing health timeout")
	}
	return s.err
}

func TestHealth_DependencyFailuresReturn503WithoutLeakingDetails(t *testing.T) {
	for _, dependency := range []string{"none", "database", "redis"} {
		t.Run(dependency, func(t *testing.T) {
			db, cache := healthStub{}, healthStub{}
			if dependency == "database" {
				db.err = errors.New("private database connection string")
			}
			if dependency == "redis" {
				cache.err = errors.New("private redis connection string")
			}
			r := gin.New()
			r.GET("/health", healthCheckHandler(db, cache))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
			if dependency == "none" {
				require.Equal(t, http.StatusOK, w.Code)
			} else {
				require.Equal(t, http.StatusServiceUnavailable, w.Code)
				require.Contains(t, w.Body.String(), dependency)
			}
			require.NotContains(t, w.Body.String(), "private")
		})
	}
}
