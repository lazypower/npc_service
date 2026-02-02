# Use a Custom LLM Endpoint

lorectl defaults to a local OpenAI-compatible endpoint at `http://localhost:11434` using the `llama3` model. Override these with flags.

## Override the endpoint
```
just lorectl-run run extraction world.md --llm-url http://localhost:8000 --llm-model my-model
```

## Provide an API key
```
just lorectl-run run extraction world.md --llm-api-key "$MY_API_KEY"
```

## Phase-only runs
You can also run individual phases with custom settings:

```
just lorectl-run run phase 1 world.md --llm-url http://localhost:8000 --llm-model my-model
```
