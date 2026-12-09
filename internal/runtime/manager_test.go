package runtime

import (
	"strings"
	"testing"

	"github.com/Arutoria2024/Siyin-Next/internal/config"
)

func TestResolveDeviceExplicitAndAutoFallback(t *testing.T) {
	origNV := nvidiaGPUProbeFn
	origVK := vulkanGPUProbeFn
	origOS := currentGOOS
	origArch := currentGOARCH
	t.Cleanup(func() {
		nvidiaGPUProbeFn = origNV
		vulkanGPUProbeFn = origVK
		currentGOOS = origOS
		currentGOARCH = origArch
	})

	// Explicit devices are always honored regardless of probes.
	nvidiaGPUProbeFn = func() bool { return false }
	vulkanGPUProbeFn = func() bool { return false }
	for _, explicit := range []string{"cpu", "vulkan", "cuda", "metal", "vulkan:0"} {
		if got := ResolveDevice(explicit); got != explicit {
			t.Errorf("ResolveDevice(%q) = %q, want %q", explicit, got, explicit)
		}
	}

	// Windows auto fallback
	currentGOOS = func() string { return "windows" }
	currentGOARCH = func() string { return "amd64" }
	if got := ResolveDevice("auto"); got != "cpu" {
		t.Errorf("windows without GPU: got %q, want cpu", got)
	}
	nvidiaGPUProbeFn = func() bool { return true }
	if got := ResolveDevice("auto"); got != "vulkan" {
		t.Errorf("windows with NVIDIA GPU: got %q, want vulkan", got)
	}
	nvidiaGPUProbeFn = func() bool { return false }
	vulkanGPUProbeFn = func() bool { return true }
	if got := ResolveDevice(""); got != "vulkan" {
		t.Errorf("windows with Vulkan GPU: got %q, want vulkan", got)
	}

	// Linux auto fallback
	currentGOOS = func() string { return "linux" }
	vulkanGPUProbeFn = func() bool { return false }
	if got := ResolveDevice("auto"); got != "cpu" {
		t.Errorf("linux CPU-only cloud PC: got %q, want cpu", got)
	}
	nvidiaGPUProbeFn = func() bool { return true }
	if got := ResolveDevice("auto"); got != "cuda" {
		t.Errorf("linux with NVIDIA GPU: got %q, want cuda", got)
	}
	nvidiaGPUProbeFn = func() bool { return false }
	vulkanGPUProbeFn = func() bool { return true }
	if got := ResolveDevice("auto"); got != "vulkan" {
		t.Errorf("linux with Vulkan GPU: got %q, want vulkan", got)
	}

	// macOS auto fallback
	currentGOOS = func() string { return "darwin" }
	currentGOARCH = func() string { return "arm64" }
	if got := ResolveDevice("auto"); got != "metal" {
		t.Errorf("darwin/arm64: got %q, want metal", got)
	}
	currentGOARCH = func() string { return "amd64" }
	if got := ResolveDevice("auto"); got != "cpu" {
		t.Errorf("darwin/amd64: got %q, want cpu", got)
	}
}

func TestParseListDevicesOutput(t *testing.T) {
	vkOut := `ggml_vulkan: Found 1 Vulkan devices:
ggml devices (2):
  #0  GPU   Vulkan0     NVIDIA GeForce RTX 4070  (11.0/11.7 GiB free)
  --   CPU   CPU         13th Gen Intel(R) Core(TM) i5-13600KF
use --device vulkan:N (or --device N) for GPU #N, --device cpu for CPU`
	if dev, ok := parseListDevicesOutput(vkOut); !ok || dev != "vulkan" {
		t.Fatalf("expected vulkan, got (%q, %v)", dev, ok)
	}

	cudaOut := `ggml devices (2):
  #0  GPU   CUDA0     Tesla T4  (14.5/15.0 GiB free)
  --   CPU   CPU       Intel Xeon`
	if dev, ok := parseListDevicesOutput(cudaOut); !ok || dev != "cuda" {
		t.Fatalf("expected cuda, got (%q, %v)", dev, ok)
	}

	cpuOnlyOut := `ggml devices (1):
  --   CPU   CPU         AMD EPYC 7763`
	if dev, ok := parseListDevicesOutput(cpuOnlyOut); !ok || dev != "cpu" {
		t.Fatalf("expected cpu, got (%q, %v)", dev, ok)
	}

	llvmpipeOut := `ggml devices (2):
  #0  GPU   Vulkan0     llvmpipe (LLVM 15.0.6, 256 bits)
  --   CPU   CPU         Generic CPU`
	if dev, ok := parseListDevicesOutput(llvmpipeOut); !ok || dev != "cpu" {
		t.Fatalf("expected software renderer to fall back to cpu, got (%q, %v)", dev, ok)
	}
}

func TestChildEnvCPUThreadsAndDoctorDeviceReport(t *testing.T) {
	cfg := config.Default(t.TempDir())
	cfg.Engine.Device = "cpu"
	cfg.Engine.Threads = 4
	mgr := NewManager(cfg)

	env := mgr.childEnv(cfg, cfg.AppRoot, "cpu")
	foundOMP, foundGGML := false, false
	for _, kv := range env {
		if kv == "OMP_NUM_THREADS=4" {
			foundOMP = true
		}
		if kv == "GGML_NUM_THREADS=4" {
			foundGGML = true
		}
	}
	if !foundOMP || !foundGGML {
		t.Fatalf("expected OMP_NUM_THREADS=4 and GGML_NUM_THREADS=4 in CPU childEnv")
	}

	items := mgr.Doctor()
	foundDevice := false
	for _, it := range items {
		if strings.Contains(it.Name, "Device") && strings.Contains(it.Detail, "cpu") {
			foundDevice = true
			break
		}
	}
	if !foundDevice {
		t.Fatalf("expected Doctor() to report resolved device, got %+v", items)
	}
}
