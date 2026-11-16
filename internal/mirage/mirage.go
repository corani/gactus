package mirage

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"os"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

const Revision = "3d03cee88c0acbe4e71b94b567ab14e6e55f40c9"
const responseCapacity = 16 << 20

//go:embed assets/mirage.cact
var weights []byte

//go:embed assets/cactus.wasm
var engine []byte

// Minified exports in the pinned Cactus 4.0.0 browser build, from cactus.js.
const (
	exportInit      = "r"
	exportLastError = "s"
	exportDescribe  = "y"
	exportLoad      = "z"
	exportModels    = "A"
	exportMalloc    = "F"
)

func Describe(rgb []byte, width, height int, options, language, keywords, modelPath string) ([]byte, error) {
	if width <= 0 || height <= 0 || width > 1<<31-1 || height > 1<<31-1 || int64(width)*int64(height) != int64(len(rgb))/3 || len(rgb)%3 != 0 {
		return nil, fmt.Errorf("invalid RGB dimensions")
	}
	data := weights
	if modelPath != "" {
		var err error
		data, err = os.ReadFile(modelPath)
		if err != nil {
			return nil, fmt.Errorf("read model: %w", err)
		}
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("model is empty")
	}
	if uint64(len(data)) >= 1<<31 || uint64(len(rgb)) >= 1<<31 {
		return nil, fmt.Errorf("model and image must each be smaller than the 2 GiB WASM heap limit")
	}
	ctx := context.Background()
	// Each invocation owns its WASM memory and model state. Closing the runtime
	// releases every guest allocation, including pointers retained by Cactus.
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(32768))
	defer r.Close(ctx)
	if err := instantiateHost(ctx, r); err != nil {
		return nil, err
	}
	compiled, err := r.CompileModule(ctx, engine)
	if err != nil {
		return nil, fmt.Errorf("compile Cactus WASM: %w", err)
	}
	m, err := r.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().
		WithStartFunctions(exportInit).WithStdout(os.Stderr).WithStderr(os.Stderr).
		WithSysWalltime().WithSysNanotime())
	if err != nil {
		return nil, fmt.Errorf("initialize Cactus WASM: %w", err)
	}
	g := guest{ctx: ctx, module: m}
	model, err := g.allocate(uint32(len(data)))
	if err != nil {
		return nil, err
	}
	if !m.Memory().Write(model, data) {
		return nil, fmt.Errorf("write WASM model: out of bounds")
	}
	if err = g.checked("load model", exportLoad, uint64(model), uint64(len(data))); err != nil {
		return nil, err
	}
	models, err := g.call(exportModels)
	if err != nil {
		return nil, err
	}
	if models&4 == 0 {
		return nil, fmt.Errorf("selected archive is not a Mirage vision model")
	}
	pixels, err := g.allocate(uint32(len(rgb)))
	if err != nil {
		return nil, err
	}
	if !m.Memory().Write(pixels, rgb) {
		return nil, fmt.Errorf("write WASM image: out of bounds")
	}
	opts, err := g.string(options)
	if err != nil {
		return nil, err
	}
	lang, err := g.string(language)
	if err != nil {
		return nil, err
	}
	keys, err := g.string(keywords)
	if err != nil {
		return nil, err
	}
	out, err := g.allocate(responseCapacity)
	if err != nil {
		return nil, err
	}
	if err = g.checked("describe image", exportDescribe, uint64(pixels), uint64(width), uint64(height), uint64(opts), uint64(lang), uint64(keys), uint64(out), responseCapacity); err != nil {
		return nil, err
	}
	result, err := g.cstring(out, responseCapacity)
	if err != nil {
		return nil, err
	}
	return normalizeResponse(bytes.Clone(result))
}

type guest struct {
	ctx    context.Context
	module api.Module
}

func (g guest) call(name string, args ...uint64) (uint64, error) {
	f := g.module.ExportedFunction(name)
	if f == nil {
		return 0, fmt.Errorf("missing Cactus WASM export %q", name)
	}
	values, err := f.Call(g.ctx, args...)
	if err != nil {
		return 0, fmt.Errorf("Cactus WASM call %q: %w", name, err)
	}
	if len(values) != 1 {
		return 0, fmt.Errorf("Cactus WASM export %q returned %d values", name, len(values))
	}
	return values[0], nil
}

func (g guest) checked(action, name string, args ...uint64) error {
	code, err := g.call(name, args...)
	if err != nil {
		return err
	}
	if int32(code) >= 0 {
		return nil
	}
	ptr, err := g.call(exportLastError)
	if err != nil {
		return err
	}
	message, err := g.cstring(uint32(ptr), 64<<10)
	if err != nil {
		return fmt.Errorf("%s failed (%d): %w", action, int32(code), err)
	}
	return fmt.Errorf("%s: %s", action, message)
}

func (g guest) allocate(size uint32) (uint32, error) {
	ptr, err := g.call(exportMalloc, uint64(size))
	if err != nil {
		return 0, err
	}
	if ptr == 0 {
		return 0, fmt.Errorf("Cactus WASM allocation of %d bytes failed", size)
	}
	return uint32(ptr), nil
}

func (g guest) string(s string) (uint32, error) {
	if s == "" {
		return 0, nil
	}
	if uint64(len(s)) >= 1<<31 {
		return 0, fmt.Errorf("string exceeds the WASM heap limit")
	}
	ptr, err := g.allocate(uint32(len(s) + 1))
	if err != nil {
		return 0, err
	}
	if !g.module.Memory().WriteString(ptr, s) || !g.module.Memory().WriteByte(ptr+uint32(len(s)), 0) {
		return 0, fmt.Errorf("write WASM string: out of bounds")
	}
	return ptr, nil
}

func (g guest) cstring(ptr, limit uint32) ([]byte, error) {
	memory := g.module.Memory()
	if ptr >= memory.Size() {
		return nil, fmt.Errorf("Cactus WASM string pointer out of bounds")
	}
	if available := memory.Size() - ptr; limit > available {
		limit = available
	}
	data, ok := memory.Read(ptr, limit)
	if !ok {
		return nil, fmt.Errorf("read Cactus WASM string: out of bounds")
	}
	end := bytes.IndexByte(data, 0)
	if end < 0 {
		return nil, fmt.Errorf("Cactus WASM response exceeded the output buffer")
	}
	return data[:end], nil
}
