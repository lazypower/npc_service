package vectorstore

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"npc_service/internal/classifier/filter"
)

type FileStore struct {
	mu   sync.Mutex
	path string
}

type storedChunk struct {
	Text           string   `json:"text"`
	Faction        string   `json:"faction"`
	Tags           []string `json:"tags"`
	Timestamp      string   `json:"timestamp"`
	NPCID          string   `json:"npc_id"`
	Shard          string   `json:"shard"`
	ContinuityHash string   `json:"continuity_hash"`
}

func (c storedChunk) toRecord() (Record, error) {
	timestamp, err := time.Parse(time.RFC3339, c.Timestamp)
	if err != nil {
		return Record{}, fmt.Errorf("parse timestamp: %w", err)
	}
	return Record{
		Text:           c.Text,
		Faction:        c.Faction,
		Tags:           c.Tags,
		Timestamp:      timestamp,
		NPCID:          c.NPCID,
		Shard:          c.Shard,
		ContinuityHash: c.ContinuityHash,
	}, nil
}

func NewFileStore(path string) (*FileStore, error) {
	if path == "" {
		return nil, fmt.Errorf("vector store path required")
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create vector store dir: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create vector store file: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close vector store file: %w", err)
	}

	return &FileStore{path: path}, nil
}

func (s *FileStore) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error {
	_ = ctx
	payload := storedChunk{
		Text:           chunk.Text(),
		Faction:        chunk.Faction(),
		Tags:           chunk.Tags(),
		Timestamp:      chunk.Timestamp().UTC().Format(time.RFC3339),
		NPCID:          chunk.NPCID(),
		Shard:          chunk.Shard(),
		ContinuityHash: chunk.ContinuityHash(),
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	file, err := os.OpenFile(s.path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open vector store file: %w", err)
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	if err := encoder.Encode(payload); err != nil {
		return fmt.Errorf("write vector store entry: %w", err)
	}
	return nil
}

func (s *FileStore) List(ctx context.Context) ([]Record, error) {
	return s.Query(ctx, QueryOptions{})
}

func (s *FileStore) Query(ctx context.Context, options QueryOptions) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, err := os.Open(s.path)
	if err != nil {
		return nil, fmt.Errorf("open vector store file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	buffer := make([]byte, 0, 64*1024)
	scanner.Buffer(buffer, 1024*1024)

	var records []Record
	for scanner.Scan() {
		if ctx != nil {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			default:
			}
		}
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var stored storedChunk
		if err := json.Unmarshal(line, &stored); err != nil {
			return nil, fmt.Errorf("decode vector store entry: %w", err)
		}
		record, err := stored.toRecord()
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan vector store file: %w", err)
	}

	return filterRecords(ctx, records, options)
}
