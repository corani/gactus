# gactus

A Go CLI that describes an image as JSON using [Mirage](https://huggingface.co/Cactus-Compute/mirage) and the [Cactus](https://github.com/cactus-compute/cactus) WebAssembly engine, hosted by [wazero](https://github.com/tetratelabs/wazero).

Both the WASM engine and the 21.6 MB model are embedded in the executable. Builds use pure Go with CGO disabled: no C/C++ compiler or libraries are required. Inference runs locally on the CPU, without Python, Node.js, a browser, server, API key, network connection, or separate weights file. It does not extract a runner or model to disk.

~~~sh
./gactus mirage photo.jpg
./gactus mirage -pretty photo.png > description.json
./gactus mirage -options '{"sections":["scene"]}' photo.jpg
cat photo.png | ./gactus mirage -pretty -
~~~

Model commands have their own options. Currently `mirage` is available; future models can add separate commands. Image-description flags go **after `mirage` and before the image path**. Use `--` before a filename starting with a dash. JPEG, PNG, and GIF are supported; GIF uses the first frame. JPEG EXIF rotation/mirroring is applied. Transparent pixels are composited onto white. Inputs are limited to 64 MiB encoded and 40 million pixels. WebP, HEIC, and TIFF require conversion first.

The JSON schema comes directly from Mirage. By default it includes scene properties, objects, bounding boxes, segmentation masks, OCR, and relationships as applicable. For example, the scene-only command on the test photo returned:

~~~json
{"scene":{"setting":"outdoors","surface":"grass","lighting":"natural","time_of_day":"day"}}
~~~

Successful inference writes one JSON document plus a newline to stdout. Diagnostics go to stderr and failures exit with status 1. Cactus sometimes emits non-finite confidence scores (such as `-nan`); these become JSON `null`, meaning unavailable. Other malformed JSON remains an error. Model output is probabilistic and can misidentify objects.

## Build

Requires the Go version in `go.mod`. Bootstrap downloads about 23 MB once from Hugging Face, with pinned revisions and SHA-256 verification. Downloads are reused after verification; the WASM engine and weights are ignored by Git. Go also fetches wazero and its dependencies on the first build.

The build helper accepts multiple actions and can run from any directory:

~~~sh
./build.sh gen test vet build
./bin/gactus mirage -pretty photo.jpg
~~~

Short flags work too: `./build.sh -g -t -v -b`. Use `help` for all actions, or `install` to install with Go. The script disables CGO and reports each command's duration. Generation is explicit: run `gen` before the first build, test, vet, or install.

To build directly with Go:

~~~sh
go generate
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o gactus .
./gactus mirage -pretty photo.jpg
~~~

Run `go generate` from the repository root to download and verify the embedded assets. It reuses files with matching checksums. Generation is an explicit step; `go build` and `go test` do not run it automatically.

Linux executables are statically linked without libc. Run bootstrap on your host first; the same assets work across targets. Cross-compile with Go's usual environment variables:

~~~sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o gactus.exe .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o gactus-macos .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o gactus-linux-arm64 .
~~~

Linux amd64 inference is tested. The above Windows amd64, macOS arm64, and Linux arm64 targets are compile-checked, but have not been run here. Wazero uses its compiler on supported amd64/arm64 platforms; other targets may use its slower interpreter.

## Mirage options

~~~sh
# Mirage options, passed through without reordering form fields
./gactus mirage -options '{"sections":["objects"],"conf":0.5}' photo.jpg

# Structured extraction
./gactus mirage -options '{"form":{"animal":{"enum":["dog","cat"]}}}' photo.jpg

# Language and recognition hints
./gactus mirage -language de -keywords 'Berlin' photo.jpg

# Override the embedded weights with a compatible Mirage .cact archive
./gactus mirage -model /path/to/mirage.cact photo.jpg

./gactus -help
./gactus mirage -help
./gactus -version
./gactus -licenses
~~~

Help, version, and license information are available at the top level. All image-description options belong to `mirage`; the old `gactus IMAGE` syntax is no longer accepted.

See the [upstream API reference](https://cactuscompute.com/blog/needle-python-docs) for options including `sections`, `fields`, `conf`, `mask_format`, and `form`. Output is buffered to 16 MiB, matching the official Python wrapper.

## WASM runtime

The wrapper runs the upstream browser/Emscripten `wasm/cactus.wasm` artifact directly in wazero. The separate WASI component does not export image description in Cactus 4.0.0. The minified imports and exports are mapped from the matching, pinned [cactus.js](https://huggingface.co/Cactus-Compute/cactus/blob/1a028f5a3972b67dd8d8752f882113d475e7ec4c/releases/4.0.0/wasm/cactus.js); JavaScript is not executed.

The host provides WASI I/O and clock functions, Emscripten heap growth, and abort handling. No host filesystem is mounted into WASM. Image and model bytes are copied into guest memory. Each call owns an isolated runtime, closed after inference, with a 2 GiB guest memory limit. Host allocations and temporary memory growth add to that limit's actual process memory usage.

WASM trades speed and memory for portable builds. One local measurement on a 5 MB JPEG took **4.3 s / 996 MiB peak RSS** versus **1.3 s / 381 MiB** for the earlier native build, including startup and decoding. These are single-run observations on Linux amd64, not general performance guarantees. Floating-point differences between the engines can also change model scores and predictions.

## Verify

~~~sh
go generate
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 GACTUS_INTEGRATION=1 go test ./...
~~~

Tests cover CLI errors and stdout cleanliness, image formats and transparency, all eight EXIF orientations, malformed metadata, non-finite JSON values, WASM hosting, and download integrity. The opt-in integration test runs the real embedded model through WASM and validates JSON output. No inference test needs a network connection after bootstrap and Go dependencies are cached.

Pinned artifacts: Cactus **4.0.0**, runtime revision `1a028f5a3972b67dd8d8752f882113d475e7ec4c`, Mirage revision `3d03cee88c0acbe4e71b94b567ab14e6e55f40c9`, wazero **v1.12.0**. Cactus and Mirage are Apache-2.0 licensed. License texts for the engine, LLVM, wazero, and Go's x/sys package ship in `licenses/` and are embedded in the executable.
