package launch

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/platform"
)

type fakeGPU struct {
	calls int
	pref  platform.GPUPref
	env   []string
	err   error
}

func (f *fakeGPU) LaunchEnv(_ context.Context, pref platform.GPUPref) ([]string, error) {
	f.calls++
	f.pref = pref
	return f.env, f.err
}

func TestApplyGPUAutoSkipsProvider(t *testing.T) {
	f := &fakeGPU{err: errors.New("不应被调用")}
	env := []string{"A=1"}
	got, err := ApplyGPU(context.Background(), f, platform.GPUAuto, env)
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 0 {
		t.Fatalf("GPUAuto 不应调用 provider，调用 %d 次", f.calls)
	}
	if len(got) != 1 || got[0] != "A=1" {
		t.Fatalf("env = %v", got)
	}
}

func TestApplyGPUHighPerfReturnsEnv(t *testing.T) {
	f := &fakeGPU{env: []string{"KUSA_GPU_PREFERENCE=high"}}
	got, err := ApplyGPU(context.Background(), f, platform.GPUHighPerf, []string{"A=1"})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 1 || f.pref != platform.GPUHighPerf {
		t.Fatalf("calls=%d pref=%q", f.calls, f.pref)
	}
	joined := strings.Join(got, " ")
	if !strings.Contains(joined, "A=1") || !strings.Contains(joined, "KUSA_GPU_PREFERENCE=high") {
		t.Fatalf("env = %v", got)
	}
}

func TestApplyGPUUnsupportedPropagates(t *testing.T) {
	f := &fakeGPU{err: platform.ErrUnsupported}
	if _, err := ApplyGPU(context.Background(), f, platform.GPUIntegrated, nil); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
	if _, err := ApplyGPU(context.Background(), nil, platform.GPUHighPerf, nil); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("nil provider err = %v, want ErrUnsupported", err)
	}
}
