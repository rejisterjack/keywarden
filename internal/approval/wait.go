package approval

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/rejisterjack/keywarden/internal/store"
)

// Wait polls until a decision or a database-clock deadline. If the caller
// disconnects, only the cleanup query may outlive it, retaining the tenant.
func Wait(ctx context.Context, st *store.Store, id uuid.UUID) (string, error) {
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for ctx.Err() == nil {
		current, err := st.GetApproval(ctx, id)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			return "", err
		}
		if current.Status != "pending" {
			return current.Status, nil
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return st.ExpireApproval(cleanup, id, "request cancelled")
}
