package mcp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// An agent reads what it can act on; what failed inside is logged, and never told.
func TestExplain(t *testing.T) {
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tt := range map[string]struct {
		ctx    context.Context
		err    error
		want   string
		logged bool
	}{
		"no document":    {context.Background(), fmt.Errorf("get: %w", domain.ErrNotFound), "no such document: search_documents gives the ids", false},
		"the agent left": {gone, errors.New("interrupted"), context.Canceled.Error(), false},
		"a failure":      {context.Background(), errors.New("disk /data is full"), "kipitdocs failed: try again later", true},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			got := (&tools{log: slog.New(slog.NewTextHandler(&log, nil))}).explain(tt.ctx, "get_document", tt.err)
			if got.Error() != tt.want || strings.Contains(log.String(), tt.err.Error()) != tt.logged {
				t.Errorf("told %q, logged %q", got, log.String())
			}
		})
	}
}
