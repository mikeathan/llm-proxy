package metadata

import (
	"context"
	"fmt"
	"strings"

	gguf_parser "github.com/gpustack/gguf-parser-go"
	"llm-proxy/models"
)

// cacheTypes are the KV cache types the estimate knows, by llama-server's names; another one is counted as f16, the
// largest in common use.
var cacheTypes = map[string]gguf_parser.GGMLType{
	"f32": gguf_parser.GGMLTypeF32, "f16": gguf_parser.GGMLTypeF16, "bf16": gguf_parser.GGMLTypeBF16,
	"q8_0": gguf_parser.GGMLTypeQ8_0, "q4_0": gguf_parser.GGMLTypeQ4_0, "q4_1": gguf_parser.GGMLTypeQ4_1,
	"iq4_nl": gguf_parser.GGMLTypeIQ4_NL, "q5_0": gguf_parser.GGMLTypeQ5_0, "q5_1": gguf_parser.GGMLTypeQ5_1,
}

func cacheType(name string) gguf_parser.GGMLType {
	if t, ok := cacheTypes[strings.ToLower(name)]; ok {
		return t
	}
	return gguf_parser.GGMLTypeF16
}

// EstimateMemory is how many bytes llama-server needs for the model with this shape, main and graphics memory together:
// the weights, the context and the working buffers. It reads the header only; nothing is loaded.
func (s *GGUFScanner) EstimateMemory(ctx context.Context, path string, shape models.LaunchShape) (bytes int64, err error) {
	gf, err := parseHeader(ctx, path)
	if err != nil {
		return 0, err
	}
	// The estimate reads keys a model of a new kind may not have.
	defer func() {
		if r := recover(); r != nil {
			bytes, err = 0, fmt.Errorf("estimate the memory of %s: %v", path, r)
		}
	}()
	options := []gguf_parser.GGUFRunEstimateOption{
		gguf_parser.WithLLaMACppContextSize(int32(shape.Context)),
		gguf_parser.WithLLaMACppLogicalBatchSize(int32(shape.Batch)),
		gguf_parser.WithLLaMACppPhysicalBatchSize(int32(shape.MicroBatch)),
		gguf_parser.WithLLaMACppCacheKeyType(cacheType(shape.CacheKeys)),
		gguf_parser.WithLLaMACppCacheValueType(cacheType(shape.CacheValues)),
	}
	if !shape.NoFlashAttention {
		options = append(options, gguf_parser.WithFlashAttention())
	}
	use := gf.EstimateLLaMACppRun(options...).SummarizeItem(false, 0, 0)
	total := use.RAM.NonUMA
	for _, gpu := range use.VRAMs {
		total += gpu.NonUMA
	}
	return int64(total), nil
}
