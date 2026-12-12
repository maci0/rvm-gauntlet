# vLLM

Put a compatible `vllm` executable on the worker's PATH and provision the runtime, model and accelerator drivers. Set `VLLM_MODEL` in the env file to an existing worker model path or a model ID. An uncached model ID can trigger a download. Use a local model path for offline runs.

```sh
sortie run --backend=ssh --host=worker --env-file model.env -d --name inference vllm
sortie port inference 8000:8000
```

From another terminal, query `http://127.0.0.1:8000/v1/models` once the model loads. The API listens on IPv4 loopback without API authentication, so use a trusted worker and client machine. No positional arguments. To change the remote port, set `VLLM_PORT` in the env file and update the tunnel.
