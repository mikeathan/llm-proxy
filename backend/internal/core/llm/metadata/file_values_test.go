package metadata_test

import (
	"context"
	"maps"
	"path/filepath"
	"testing"

	"llm-proxy/internal/core/llm/metadata"
	"llm-proxy/internal/testing/utils"
	"llm-proxy/models"
)

func TestGGUFScanner_FileValues(t *testing.T) {
	scanner := metadata.NewGGUFScanner()
	t.Run("reads the stored sampling values whatever scalar type they have", func(t *testing.T) {
		got, err := scanner.FileValues(context.Background(), utils.WriteGGUF(t, 32768,
			utils.GGUFKey{Key: "general.sampling.temp", Type: utils.GGUFFloat32, Value: float32(0.6)},
			utils.GGUFKey{Key: "general.sampling.top_k", Type: utils.GGUFInt32, Value: int32(20)},
			utils.GGUFKey{Key: "general.sampling.top_p", Type: utils.GGUFString, Value: "0.95"},
			utils.GGUFKey{Key: "general.sampling.sequence", Type: utils.GGUFString, Value: "kpt"},
		))
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"temp": "0.6", "top_k": "20", "top_p": "0.95", "sequence": "kpt"}
		if !maps.Equal(got.Sampling, want) || got.ContextLength != 32768 {
			t.Fatalf("got %+v, want sampling %v and context 32768", got, want)
		}
	})
	t.Run("says how many layers are for drafting", func(t *testing.T) {
		got, err := scanner.FileValues(context.Background(), utils.WriteGGUF(t, 4096, utils.GGUFKey{Key: "llama.nextn_predict_layers", Type: utils.GGUFUint32, Value: uint32(1)}))
		if err != nil || got.DraftLayers != 1 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("a file without them has none", func(t *testing.T) {
		got, err := scanner.FileValues(context.Background(), utils.WriteGGUF(t, 4096))
		if err != nil || len(got.Sampling) != 0 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("a file that is not a model is an error", func(t *testing.T) {
		if _, err := scanner.FileValues(context.Background(), filepath.Join(t.TempDir(), "none.gguf")); err == nil {
			t.Fatal("want an error")
		}
	})
}

func TestGGUFScanner_EstimateMemory(t *testing.T) {
	path := utils.WriteGGUF(t, 32768,
		utils.GGUFKey{Key: "llama.embedding_length", Type: utils.GGUFUint32, Value: uint32(4096)},
		utils.GGUFKey{Key: "llama.attention.head_count", Type: utils.GGUFUint32, Value: uint32(32)},
		utils.GGUFKey{Key: "llama.attention.head_count_kv", Type: utils.GGUFUint32, Value: uint32(8)},
	)
	need := func(shape models.LaunchShape) int64 {
		t.Helper()
		n, err := metadata.NewGGUFScanner().EstimateMemory(context.Background(), path, shape)
		if err != nil || n <= 0 {
			t.Fatalf("%+v: %d, %v", shape, n, err)
		}
		return n
	}
	base := need(models.LaunchShape{Context: 8192})
	// One layer of 1024 key and 1024 value numbers a token, 2 bytes each: 8192 more tokens are 32 MiB.
	if grown := need(models.LaunchShape{Context: 16384}) - base; grown < 32<<20 || grown > 48<<20 {
		t.Errorf("8192 more tokens need %d bytes more, want about 32 MiB", grown)
	}
	if small := need(models.LaunchShape{Context: 8192, CacheKeys: "q8_0", CacheValues: "q8_0"}); small >= base {
		t.Errorf("a quantized cache needs %d, not less than %d", small, base)
	}
}
