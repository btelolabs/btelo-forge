package wgpu

import (
	"bytes"
	"context"
	"testing"

	"github.com/btelolabs/btelo-forge/internal/gpu"
)

const addOne = `
@group(0) @binding(0) var<storage, read> from: array<u32>;
@group(0) @binding(1) var<storage, read_write> into: array<u32>;

@compute @workgroup_size(64)
fn main(@builtin(global_invocation_id) id: vec3u) {
    if (id.x < arrayLength(&from)) { into[id.x] = from[id.x] + 0x01010101u; }
}
`

// bench is a device with what one test made on it, released when the test ends.
type bench struct {
	*testing.T
	d gpu.Device
}

func newBench(t *testing.T) bench {
	t.Helper()
	d, err := Shared()
	if err != nil {
		t.Skip(err)
	}
	return bench{t, d}
}

func (b bench) keep(r interface{ Release() }, err error) {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(r.Release)
}

func (b bench) buffer(size int, usage gpu.BufferUsage) gpu.Buffer {
	b.Helper()
	buf, err := b.d.Buffer(gpu.BufferDesc{Label: "test", Size: uint64(size), Usage: usage})
	b.keep(buf, err)
	return buf
}

func (b bench) submit(record func(gpu.Encoder)) {
	b.Helper()
	enc, err := b.d.Encoder()
	if err != nil {
		b.Fatal(err)
	}
	record(enc)
	if err := enc.Submit(); err != nil {
		b.Fatal(err)
	}
}

func (b bench) read(buf gpu.Buffer, size int) []byte {
	b.Helper()
	out := make([]byte, size)
	if err := b.d.ReadBuffer(context.Background(), buf, out); err != nil {
		b.Fatal(err)
	}
	return out
}

// Pipelines made one after another each go on working: with their layouts released early, the handle of one was taken by
// the next, and passes did nothing.
func TestPipelinesKeepWorkingAfterOthersAreMade(t *testing.T) {
	b := newBench(t)
	const size = 4096
	from, into := b.buffer(size, gpu.BufferStorage|gpu.BufferCopyDst), b.buffer(size, gpu.BufferStorage|gpu.BufferCopySrc)
	staging := b.buffer(size, gpu.BufferMapRead|gpu.BufferCopyDst)
	shader, err := b.d.Shader("add one", addOne)
	b.keep(shader, err)
	layout, err := b.d.BindLayout([]gpu.BindEntry{
		{Slot: 0, Stage: gpu.StageCompute, Kind: gpu.BindStorageRead},
		{Slot: 1, Stage: gpu.StageCompute, Kind: gpu.BindStorage},
	})
	b.keep(layout, err)
	group, err := b.d.BindGroup(layout, []gpu.Binding{{Slot: 0, Buffer: from, Size: size}, {Slot: 1, Buffer: into, Size: size}})
	b.keep(group, err)
	pipes := make([]gpu.ComputePipeline, 8)
	for i := range pipes {
		pipes[i], err = b.d.ComputePipeline(gpu.ComputeDesc{Label: "add one", Shader: shader, Entry: "main", Layouts: []gpu.BindLayout{layout}})
		b.keep(pipes[i], err)
	}
	for round := range 5 {
		for i, pipe := range pipes {
			v := byte(round*len(pipes) + i + 1)
			if err := b.d.WriteBuffer(from, 0, bytes.Repeat([]byte{v}, size)); err != nil {
				t.Fatal(err)
			}
			b.submit(func(enc gpu.Encoder) {
				p, err := enc.Compute()
				if err != nil {
					t.Fatal(err)
				}
				p.SetPipeline(pipe)
				p.SetBindGroup(0, group)
				p.Dispatch(size/4/64, 1, 1)
				if err := p.End(); err != nil {
					t.Fatal(err)
				}
				enc.CopyBuffer(into, staging, size)
			})
			if got := b.read(staging, size); !bytes.Equal(got, bytes.Repeat([]byte{v + 1}, size)) {
				t.Fatalf("round %d, pipeline %d: wrote %d and got %v…", round, i, v, got[:8])
			}
		}
	}
}

// What is written to a storage buffer is there for the work submitted right after it.
func TestAWrittenStorageBufferIsReadAsWritten(t *testing.T) {
	b := newBench(t)
	for _, size := range []int{4 << 10, 16 << 10, 256 << 10} {
		buf := b.buffer(size, gpu.BufferStorage|gpu.BufferCopyDst|gpu.BufferCopySrc)
		staging := b.buffer(size, gpu.BufferMapRead|gpu.BufferCopyDst)
		for v := byte(1); v <= 40; v++ {
			want := bytes.Repeat([]byte{v}, size)
			if err := b.d.WriteBuffer(buf, 0, want); err != nil {
				t.Fatal(err)
			}
			b.submit(func(enc gpu.Encoder) { enc.CopyBuffer(buf, staging, uint64(size)) })
			if got := b.read(staging, size); !bytes.Equal(got, want) {
				t.Fatalf("%d bytes, write %d: %d of them had arrived", size, v, bytes.Count(got, []byte{v}))
			}
		}
	}
}
