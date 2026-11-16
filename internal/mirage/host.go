package mirage

import (
	"context"
	"fmt"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// The pinned browser module uses Emscripten's minified import names under "a".
// Re-export WASI functions under those names and provide the remaining hooks.
func instantiateHost(ctx context.Context, r wazero.Runtime) error {
	_, err := wasi_snapshot_preview1.Instantiate(ctx, r)
	if err != nil {
		return fmt.Errorf("initialize WASI: %w", err)
	}
	wasi := r.Module(wasi_snapshot_preview1.ModuleName)
	b := r.NewHostModuleBuilder("a")
	for alias, name := range map[string]string{
		"b": "fd_close", "c": "fd_write", "g": "fd_seek", "h": "fd_read",
		"j": "environ_get", "k": "environ_sizes_get", "l": "clock_time_get",
	} {
		def := wasi.ExportedFunctionDefinitions()[name]
		if def == nil {
			return fmt.Errorf("missing WASI function %s", name)
		}
		fn, ok := def.GoFunction().(api.GoModuleFunction)
		if !ok {
			return fmt.Errorf("unsupported WASI implementation of %s", name)
		}
		b.NewFunctionBuilder().WithGoModuleFunction(fn, def.ParamTypes(), def.ResultTypes()).Export(alias)
	}
	b.NewFunctionBuilder().WithFunc(func(uint32, uint32, uint32) { panic("Cactus WASM C++ exception") }).Export("a")
	b.NewFunctionBuilder().WithFunc(func() { panic("Cactus WASM aborted") }).Export("e")
	b.NewFunctionBuilder().WithFunc(growHeap).Export("m")
	// Inference takes bytes directly; no host filesystem is mounted. Unsupported
	// Emscripten syscalls return -ENOSYS (52), never pretend to succeed.
	b.NewFunctionBuilder().WithFunc(func(uint32, uint32, uint32) int32 { return -52 }).Export("d")                         // fcntl64
	b.NewFunctionBuilder().WithFunc(func(uint32, uint32, uint32) int32 { return -52 }).Export("i")                         // ioctl
	b.NewFunctionBuilder().WithFunc(func(uint32, uint32, uint32, uint32) int32 { return -52 }).Export("p")                 // openat
	b.NewFunctionBuilder().WithFunc(func(uint32) int32 { return -52 }).Export("n")                                         // rmdir
	b.NewFunctionBuilder().WithFunc(func(uint32, uint32, uint32) int32 { return -52 }).Export("o")                         // unlinkat
	b.NewFunctionBuilder().WithFunc(func(uint32, uint32, uint32, uint32, uint32, uint64) int32 { return -52 }).Export("f") // munmap
	_, err = b.Instantiate(ctx)
	return err
}

func growHeap(_ context.Context, m api.Module, requested uint32) uint32 {
	const pageSize = 65536
	const maxHeap = 2 << 30
	if requested > maxHeap {
		return 0
	}
	current := m.Memory().Size()
	if requested <= current {
		return 1
	}
	// Emscripten's growth policy avoids copying on every small allocation.
	for _, divisor := range []uint32{1, 2, 4} {
		target := max(requested, min(current+current/(5*divisor), requested+(96<<20)))
		target = min(target, maxHeap)
		if _, ok := m.Memory().Grow((target - current + pageSize - 1) / pageSize); ok {
			return 1
		}
	}
	return 0
}
