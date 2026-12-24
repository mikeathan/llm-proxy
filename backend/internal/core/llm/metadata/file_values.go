package metadata

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	gguf_parser "github.com/gpustack/gguf-parser-go"
	"llm-proxy/models"
)

const samplingPrefix = "general.sampling."

// FileValues reads the settings the model's file recommends for itself. It reads the header only, like Scan.
func (s *GGUFScanner) FileValues(ctx context.Context, path string) (models.ModelFileValues, error) {
	gf, err := parseHeader(ctx, path)
	if err != nil {
		return models.ModelFileValues{}, err
	}
	arch := gf.Architecture()
	out := models.ModelFileValues{
		ContextLength: int(arch.MaximumContextLength),
		Layers:        int(arch.BlockCount),
		Sampling:      map[string]string{},
	}
	for _, kv := range gf.Header.MetadataKV {
		if name, ok := strings.CutPrefix(kv.Key, samplingPrefix); ok {
			if text := scalarText(kv); text != "" {
				out.Sampling[name] = text
			}
		}
	}
	return out, nil
}

// scalarText is the value as llama-server reads it: any scalar type counts, and a list does not.
func scalarText(kv gguf_parser.GGUFMetadataKV) string {
	switch kv.ValueType {
	case gguf_parser.GGUFMetadataValueTypeArray:
		return ""
	case gguf_parser.GGUFMetadataValueTypeFloat32:
		return strconv.FormatFloat(float64(kv.ValueFloat32()), 'g', -1, 32)
	case gguf_parser.GGUFMetadataValueTypeFloat64:
		return strconv.FormatFloat(kv.ValueFloat64(), 'g', -1, 64)
	}
	return fmt.Sprint(kv.Value)
}
