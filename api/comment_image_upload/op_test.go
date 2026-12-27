package comment_image_upload

import (
	"context"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

func TestExecuteUnsupported(t *testing.T) {
	_, err := Execute(context.Background(), nil, apiutil.Identity{}, Query{Image: []byte("x")})
	if err == nil {
		t.Fatal("expected unsupported error")
	}
	ae, ok := err.(*apierr.ApiError)
	if !ok || ae.Kind != apierr.KindUnsupported {
		t.Fatalf("expected KindUnsupported, got %v", err)
	}
}
