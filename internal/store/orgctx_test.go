package store

import (
	"context"
	"github.com/google/uuid"
	"github.com/rejisterjack/keywarden/internal/fail"
	"testing"
)

func TestOrganizationScope(t *testing.T) {
	root := context.Background()
	single := &Store{singleTenant: true, defaultOrgID: DefaultOrgID}
	multi := &Store{}
	for _, ctx := range []context.Context{root, WithOrg(root, uuid.Nil)} {
		if org, err := multi.org(ctx); org != uuid.Nil || !fail.IsStatus(err, 401) {
			t.Fatal("missing organization must be refused")
		}
		if org, err := single.org(ctx); org != DefaultOrgID || err != nil {
			t.Fatal("single tenant default missing")
		}
	}
	id := uuid.New()
	ctx := WithAdmin(WithOrg(root, id), "reviewer")
	if AdminFrom(root) != "" || AdminFrom(ctx) != "reviewer" {
		t.Fatal("admin context leaked")
	}
	for _, s := range []*Store{single, multi} {
		if org, err := s.org(ctx); org != id || err != nil {
			t.Fatal("explicit organization lost")
		}
	}
}
