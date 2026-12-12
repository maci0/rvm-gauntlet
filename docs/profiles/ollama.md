# Ollama

Put `ollama` on the worker's PATH and provision any models and accelerator drivers it needs. The profile runs `ollama serve` on IPv4 loopback with cloud features disabled. The local API is unauthenticated, so use a trusted worker and client machine.

```sh
sortie run --backend=ssh --host=worker -d --name models ollama
sortie port models 11434:11434
```

From another terminal, query `http://127.0.0.1:11434/api/tags` to list available models. Use `OLLAMA_MODELS` to select an existing worker model directory and `OLLAMA_PORT` to change the remote port. Adjust the tunnel to match. No positional arguments.
