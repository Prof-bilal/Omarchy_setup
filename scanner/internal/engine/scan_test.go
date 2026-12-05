package engine

import (
	"context"
	"errors"
	"testing"
)

type scannerFunc func(context.Context, ScanRequest) (Inventory, error)

func (f scannerFunc) Scan(ctx context.Context, req ScanRequest) (Inventory, error) {
	return f(ctx, req)
}

func TestScanServiceValidatesRequestAndPropagatesCancellation(t *testing.T) {
	service := ScanService{Scanner: scannerFunc(func(context.Context, ScanRequest) (Inventory, error) {
		t.Fatal("scanner called for invalid request")
		return Inventory{}, nil
	})}
	if _, err := service.Scan(context.Background(), ScanRequest{}, nil); err == nil {
		t.Fatal("empty home accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Scan(ctx, ScanRequest{Home: "/home/test"}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request: %v", err)
	}
}

func TestScanServiceReturnsInventory(t *testing.T) {
	want := Inventory{Notes: []string{"partial inventory"}}
	service := ScanService{Scanner: scannerFunc(func(_ context.Context, req ScanRequest) (Inventory, error) {
		if req.Home != "/home/test" {
			t.Fatalf("home = %q", req.Home)
		}
		return want, nil
	})}
	got, err := service.Scan(context.Background(), ScanRequest{Home: "/home/test"}, nil)
	if err != nil || len(got.Notes) != 1 || got.Notes[0] != want.Notes[0] {
		t.Fatalf("inventory = %+v, err = %v", got, err)
	}
}
