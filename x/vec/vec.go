package vec

// DEFAULT_EMBEDDINGS_DIMENSIONS is the vector dimensionality expected by the default embeddings table and model.
const DEFAULT_EMBEDDINGS_DIMENSIONS int = 384

// DEFAULT_EMBEDDINGS_MODEL is the default model used to generate embeddings.
// Because this is what https://github.ngxson.com/wllama/examples/basic/ uses
// and it is small. This decision may be revisited.
const DEFAULT_EMBEDDINGS_MODEL string = "hf.co/unsloth/bge-small-en-v1.5-GGUF:F16"

// DEFAULT_EMBEDDER_URI is the default sfomuseum/go-embeddings embedder URI.
const DEFAULT_EMBEDDER_URI string = "ollama://"
