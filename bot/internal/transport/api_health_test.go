package transport

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

type healthStub struct{ err error }

func (s healthStub) Ping(ctx context.Context) error {
	if _, ok := ctx.Deadline(); !ok {
		return errors.New("missing health timeout")
	}
	return s.err
}

func TestBotHealth_DependencyFailureReturns503(t *testing.T) {
	for _, failed := range []bool{false, true} {
		db := healthStub{}
		if failed {
			db.err = errors.New("private connection details")
		}
		h := &APIHandler{db: db}
		w := httptest.NewRecorder()
		h.handleHealth(w, httptest.NewRequest(http.MethodGet, "/health", nil))
		status := http.StatusOK
		if failed {
			status = http.StatusServiceUnavailable
		}
		require.Equal(t, status, w.Code)
		require.NotContains(t, w.Body.String(), "private")
	}
}
