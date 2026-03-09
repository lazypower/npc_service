// cmd/asterine-router/main.go
package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"npc_service/internal/classifier/post"
	"npc_service/internal/classifier/pre"
	classifierqueue "npc_service/internal/classifier/queue"
	"npc_service/internal/config"
	"npc_service/internal/contextshaper"
	"npc_service/internal/contextstore"
	"npc_service/internal/executor"
	"npc_service/internal/knowledge"
	"npc_service/internal/llm"
	"npc_service/internal/llm/ollama"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
	"npc_service/internal/transport"
	"npc_service/internal/tts"
	"npc_service/internal/tts/voices"
	"npc_service/internal/vectorstore"
	"npc_service/internal/version"
	asterineide "npc_service/ui/asterine-ide"
)

// spaHandler wraps a file server to fall back to index.html for SPA routing
func spaHandler(fileServer http.Handler, staticFS fs.FS, indexHTML []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}

		// Check if file exists in the embedded FS
		if _, err := fs.Stat(staticFS, path); err != nil {
			// For SPA routing, serve index.html for non-asset paths
			if !strings.HasPrefix(r.URL.Path, "/_app/") &&
				!strings.HasPrefix(r.URL.Path, "/api/") &&
				!strings.HasPrefix(r.URL.Path, "/ws/") &&
				!strings.Contains(r.URL.Path, ".") {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Write(indexHTML)
				return
			}
		}

		fileServer.ServeHTTP(w, r)
	})
}

// cors middleware for local development
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Max-Age", "86400")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func main() {
	// Parse flags
	showVersion := flag.Bool("version", false, "Print version information and exit")
	flag.BoolVar(showVersion, "v", false, "Print version information and exit (shorthand)")
	flag.Parse()

	// Handle --version flag
	if *showVersion {
		info := version.GetRouterInfo()
		fmt.Println(info.String())
		os.Exit(0)
	}

	// Print startup banner with version
	info := version.GetRouterInfo()
	log.Printf("Starting %s", info.Short())

	// Load configuration
	cfg, err := config.LoadDefault()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize NPC registry
	reg, err := registry.NewFileRegistry("data/npcs")
	if err != nil {
		log.Fatalf("Failed to initialize registry: %v", err)
	}
	personas := reg.List()
	log.Printf("Loaded %d NPC personas:", len(personas))
	for _, p := range personas {
		log.Printf("  - %s (%s)", p.Name, p.ID)
	}

	// Initialize context store
	store := contextstore.NewInMemoryStore()

	// Start background sweeper
	stopCh := make(chan struct{})
	defer close(stopCh)

	idleTimeout := time.Duration(cfg.Context.IdleTimeoutSec) * time.Second
	cleanupInterval := time.Duration(cfg.Context.CleanupIntervalSec) * time.Second
	store.StartSweeper(idleTimeout, cleanupInterval, cfg.Context.MaxSessions, stopCh)
	log.Printf("Context sweeper started (idle: %v, interval: %v, max: %d)",
		idleTimeout, cleanupInterval, cfg.Context.MaxSessions)

	// Initialize router
	routerCfg := cfg.Routing.ToRouterConfig()
	rtr, err := router.New(routerCfg)
	if err != nil {
		log.Fatalf("Failed to initialize router: %v", err)
	}
	log.Printf("Router initialized (default model: %s)", routerCfg.DefaultModel)

	// Initialize Ollama client
	ollamaClient := ollama.NewClient(ollama.Config{
		Endpoint:  cfg.LLM.OllamaEndpoint,
		TimeoutMS: cfg.LLM.TimeoutMs,
	})

	// Soft health check for Ollama (warn but don't fail startup)
	testCtx, testCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer testCancel()
	testReq := llm.GenerateRequest{
		Ctx:     testCtx,
		Persona: registry.Persona{ID: "_health_check_", Body: "test"},
		Session: &npc.SessionContext{NPCID: "_health"},
		Target:  router.ModelTarget{Name: routerCfg.DefaultModel, Endpoint: cfg.LLM.OllamaEndpoint},
		Prompt:  "Say OK",
	}
	testErr := ollamaClient.Generate(testReq, func(string) error { return nil })
	if testErr != nil {
		log.Printf("WARNING: Ollama health check failed: %v (service will start anyway)", testErr)
	} else {
		log.Printf("Ollama client initialized (endpoint: %s, model: %s)", cfg.LLM.OllamaEndpoint, routerCfg.DefaultModel)
	}

	// Initialize LLM queue
	queue := executor.NewQueue(cfg.LLM.QueueSize)
	queue.Start(ollamaClient)
	log.Printf("LLM queue started (size: %d)", cfg.LLM.QueueSize)

	// Initialize context shaper (Phase 7)
	tokenizer := &contextshaper.SimpleTokenizer{}
	summarizer := &contextshaper.StubSummarizer{}
	shaper := contextshaper.New(cfg.Context, tokenizer, summarizer)
	log.Printf("Context shaper initialized (raw_turns: %d, max_tokens: %d, summary_target: %d)",
		cfg.Context.RawTurns, cfg.Context.MaxContextTokens, cfg.Context.SummaryTargetTokens)

	// Initialize classifier queue (Phase 9)
	preClassifier := pre.New()
	postClassifier := post.New()
	postQueueSize := cfg.LLM.QueueSize
	if postQueueSize < 1 {
		postQueueSize = 10
	}
	var vecStore classifierqueue.VectorStore
	fileStore, err := vectorstore.NewFileStore("data/vectorstore.jsonl")
	if err != nil {
		log.Printf("Vector store init failed: %v; falling back to in-memory", err)
		vecStore = vectorstore.NewInMemory()
	} else {
		vecStore = fileStore
	}
	postQueue := classifierqueue.New(postQueueSize, postClassifier, vecStore)
	postQueue.Start()
	log.Printf("Post-classifier queue started (size: %d)", postQueueSize)

	// Initialize knowledge middleware (optional)
	var knowledgeMiddleware *knowledge.Middleware
	var knowledgeStore *knowledge.Store
	if cfg.Knowledge.Enabled && cfg.Knowledge.EntitiesDir != "" {
		// Apply default knowledge level to store config
		storeCfg := knowledge.DefaultStoreConfig()
		if cfg.Knowledge.DefaultKnowledgeLevel != "" {
			storeCfg.DefaultTier = knowledge.KnowledgeTier(cfg.Knowledge.DefaultKnowledgeLevel)
		}
		var loadErr error
		knowledgeStore, loadErr = knowledge.LoadFromDir(cfg.Knowledge.EntitiesDir, storeCfg)
		if loadErr != nil {
			log.Printf("WARNING: Knowledge store load failed: %v (knowledge disabled)", loadErr)
		} else {
			// Configure middleware with LCRM settings
			memoryBias := cfg.Knowledge.ResolutionMemoryBias
			if memoryBias <= 0 {
				memoryBias = 0.05 // default
			}
			middlewareCfg := knowledge.MiddlewareConfig{
				TokenBudget:  cfg.Knowledge.FactTokenBudget,
				EnableMemory: cfg.Knowledge.EnableResolutionMemory,
				MemoryBias:   memoryBias,
			}
			knowledgeMiddleware = knowledge.NewMiddlewareWithConfig(knowledgeStore, middlewareCfg)
			log.Printf("Knowledge middleware initialized (entities: %d, facts: %d, budget: %d, default_tier: %s, lcrm: %v)",
				knowledgeStore.Count(), knowledgeStore.FactCount(), cfg.Knowledge.FactTokenBudget, storeCfg.DefaultTier, cfg.Knowledge.EnableResolutionMemory)
		}
	} else {
		log.Println("Knowledge middleware disabled")
	}

	// Initialize executor
	policy, err := executor.NewFallbackPolicy(cfg.Executor.FallbackPolicy)
	if err != nil {
		log.Fatalf("Failed to initialize fallback policy: %v", err)
	}
	debugCfg := executor.DebugConfig{
		LogPrompts: cfg.Debug.LogPrompts,
	}
	exec := executor.New(queue, policy, shaper, preClassifier, postQueue, knowledgeMiddleware, debugCfg)
	log.Printf("Executor initialized (fallback policy: %s, debug.log_prompts: %v)", cfg.Executor.FallbackPolicy, cfg.Debug.LogPrompts)

	// Initialize TTS adapter (Phase 8) + voice library
	var ttsAdapter tts.TTSAdapter
	var voiceLibrary *voices.Library
	if cfg.TTS.Enabled {
		if strings.ToLower(cfg.TTS.Engine) == "fish" {
			adapter, lib, err := tts.NewFishAdapterFromConfig(cfg.TTS)
			if err != nil {
				log.Fatalf("Failed to initialize Fish TTS: %v", err)
			}
			ttsAdapter = adapter
			voiceLibrary = lib
			log.Printf("TTS initialized (engine: fish, voices: %d, backend: %s)",
				len(lib.List()), cfg.TTS.Fish.BackendURL)
		} else {
			adapter, err := tts.NewAdapter(cfg.TTS)
			if err != nil {
				log.Fatalf("Failed to initialize TTS adapter: %v", err)
			}
			ttsAdapter = adapter
			log.Printf("TTS initialized (engine: %s, format: %s, sample_rate: %d)",
				cfg.TTS.Engine, cfg.TTS.OutputFormat, cfg.TTS.SampleRate)
		}
	} else {
		log.Println("TTS disabled")
	}

	// Setup WebSocket handler
	wsHandler := &transport.WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      ttsAdapter,
	}

	// Setup HTTP fallback handler
	audioDir := "audio"
	serverURL := fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
	httpHandler := &transport.HTTPHandler{
		Store:     store,
		Reg:       reg,
		Router:    rtr,
		Executor:  exec,
		AudioDir:  audioDir,
		ServerURL: serverURL,
	}

	// Setup TTS endpoints (Phase 8)
	var httpTTSHandler *transport.HTTPTTSHandler
	var wsTTSHandler *transport.WSTTSHandler
	if ttsAdapter != nil {
		httpTTSHandler = &transport.HTTPTTSHandler{TTS: ttsAdapter}
		wsTTSHandler = &transport.WSTTSHandler{TTS: ttsAdapter}
	}

	// Setup simplified NPC message handler
	npcMessageHandler := &transport.NPCMessageHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      ttsAdapter,
	}

	// Setup NPC CRUD API handler
	npcAPIHandler := &transport.NPCAPIHandler{
		Reg: reg,
	}

	// Setup HTTP server
	mux := http.NewServeMux()
	mux.Handle("/npc/message", npcMessageHandler)
	mux.Handle("/ws/v1", wsHandler)
	mux.Handle("/v1/interact", httpHandler)

	// TTS endpoints (Phase 8)
	if httpTTSHandler != nil {
		mux.Handle("/tts/text", httpTTSHandler)
		log.Println("TTS HTTP endpoint registered: POST /tts/text")
	}
	if wsTTSHandler != nil {
		mux.Handle("/tts/stream", wsTTSHandler)
		log.Println("TTS WebSocket endpoint registered: ws:// /tts/stream")
	}

	// Serve audio files
	mux.Handle("/audio/", http.StripPrefix("/audio/", http.FileServer(http.Dir(audioDir))))

	// NPC CRUD API (v2)
	mux.Handle("/api/v2/npcs", npcAPIHandler)
	mux.Handle("/api/v2/npcs/", npcAPIHandler)
	log.Println("NPC API endpoints registered: /api/v2/npcs")

	// Voice library API (v1)
	if voiceLibrary != nil {
		voiceAPIHandler := &transport.VoiceAPIHandler{
			Library: voiceLibrary,
			Reg:     reg,
		}
		mux.Handle("/api/v1/voices", voiceAPIHandler)
		mux.Handle("/api/v1/voices/", voiceAPIHandler)
		log.Printf("Voice API endpoints registered: /api/v1/voices (%d voices loaded)", len(voiceLibrary.List()))
	}

	// Graph API (read-only knowledge graph)
	if knowledgeStore != nil {
		graphAPIHandler := transport.NewGraphAPIHandler(knowledgeStore)
		mux.Handle("/api/v1/graph/", graphAPIHandler)
		log.Printf("Graph API endpoints registered: /api/v1/graph/{entities,claims,relations}")
	}

	// Add a simple health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "OK - %d sessions active\n", store.Size())
	})

	// Serve embedded static IDE files
	if buildFS, err := fs.Sub(asterineide.Build, "build"); err == nil {
		// Check if the embedded FS has content (index.html exists)
		if indexHTML, err := fs.ReadFile(buildFS, "index.html"); err == nil {
			ideFS := http.FileServer(http.FS(buildFS))
			mux.Handle("/", spaHandler(ideFS, buildFS, indexHTML))
			log.Println("IDE static files served from embedded bundle")
		} else {
			log.Println("IDE not available: run 'just ide-build' to embed static files")
		}
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)

	// Wrap with CORS middleware for local development
	handler := cors(mux)

	server := &http.Server{
		Addr:         addr,
		Handler:      handler,
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeoutMs) * time.Millisecond,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeoutMs) * time.Millisecond,
	}

	log.Printf("Listening on %s", addr)
	log.Printf("NPC Message endpoint: http://localhost%s/npc/message", addr)
	log.Printf("WebSocket endpoint: ws://localhost%s/ws/v1", addr)
	log.Printf("HTTP endpoint: http://localhost%s/v1/interact", addr)
	log.Printf("NPC API: http://localhost%s/api/v2/npcs", addr)
	if knowledgeStore != nil {
		log.Printf("Graph API: http://localhost%s/api/v1/graph/", addr)
	}
	log.Printf("Audio files: http://localhost%s/audio/", addr)
	log.Printf("Health check: http://localhost%s/health", addr)

	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
