package mirage

import (
	"bytes"
	"context"
	"testing"

	"github.com/tetratelabs/wazero"
)

func TestWASMHosting(t *testing.T) {
	ctx := context.Background()
	// Exercise the real pinned module and every import signature without running
	// expensive model inference. Limit memory to make growth failure testable.
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter().WithMemoryLimitPages(512))
	t.Cleanup(func() { r.Close(ctx) })
	if err := instantiateHost(ctx, r); err != nil {
		t.Fatal(err)
	}
	compiled, err := r.CompileModule(ctx, engine)
	if err != nil {
		t.Fatal(err)
	}
	m, err := r.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithStartFunctions(exportInit))
	if err != nil {
		t.Fatal(err)
	}
	g := guest{ctx: ctx, module: m}
	ptr, err := g.string("hello, WASM")
	if err != nil {
		t.Fatal(err)
	}
	before := m.Memory().Size()
	if growHeap(ctx, m, before+65536) != 1 || m.Memory().Size() <= before {
		t.Fatal("heap did not grow")
	}
	got, err := g.cstring(ptr, 64)
	if err != nil || !bytes.Equal(got, []byte("hello, WASM")) {
		t.Fatalf("growth corrupted memory: %q %v", got, err)
	}
	if growHeap(ctx, m, 33<<20) != 0 {
		t.Fatal("growth beyond runtime limit succeeded")
	}
	if growHeap(ctx, m, 1<<31+1) != 0 {
		t.Fatal("growth beyond Emscripten limit succeeded")
	}
	if growHeap(ctx, m, m.Memory().Size()) != 1 {
		t.Fatal("unnecessary growth failed")
	}
	if _, err := g.cstring(m.Memory().Size(), 1); err == nil {
		t.Fatal("out-of-bounds string accepted")
	}
	if _, err := g.cstring(ptr, 2); err == nil {
		t.Fatal("unterminated string accepted")
	}
	if _, err := g.call("missing"); err == nil {
		t.Fatal("missing export accepted")
	}
	// Engine error text must cross the WASM boundary without crashing Go.
	badModel, err := g.string("not a model")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.checked("load model", exportLoad, uint64(badModel), 11); err == nil {
		t.Fatal("invalid model accepted")
	}
}

func TestInvalidRGB(t *testing.T) {
	for _, size := range [][2]int{{0, 1}, {1, 0}, {-1, 1}, {2, 2}, {1 << 31, 1}} {
		if _, err := Describe([]byte{0, 0, 0}, size[0], size[1], "{}", "", "", ""); err == nil {
			t.Fatalf("accepted %v", size)
		}
	}
}
