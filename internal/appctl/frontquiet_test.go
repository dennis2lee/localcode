package appctl

import (
	"context"
	"testing"
	"time"
)

func TestFrontQuietOfIsNeverShorterThanTheUsual(t *testing.T) {
	ctx := context.Background()
	if got := FrontQuietOf(ctx); got != frontQuiet {
		t.Errorf("no quiet asked: %s", got)
	}
	if got := FrontQuietOf(WithFrontQuiet(ctx, time.Second)); got != frontQuiet {
		t.Errorf("a shorter quiet asked: %s", got)
	}
	if got := FrontQuietOf(WithFrontQuiet(ctx, PersonQuiet)); got != PersonQuiet {
		t.Errorf("ten seconds asked: %s", got)
	}
}
