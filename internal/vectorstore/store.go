package vectorstore

import (
	"context"
	"strings"
	"sync"
	"time"

	"npc_service/internal/classifier/filter"
)

type Record struct {
	Text           string
	Faction        string
	Tags           []string
	Timestamp      time.Time
	NPCID          string
	Shard          string
	ContinuityHash string
}

type QueryOptions struct {
	NPCID   string
	Faction string
	Tags    []string
	Limit   int
}

type Store struct {
	mu      sync.Mutex
	records []Record
}

func NewInMemory() *Store {
	return &Store{}
}

func (s *Store) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error {
	_ = ctx
	record := recordFromChunk(chunk)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.records = append(s.records, record)
	return nil
}

func (s *Store) List(ctx context.Context) ([]Record, error) {
	return s.Query(ctx, QueryOptions{})
}

func (s *Store) Query(ctx context.Context, options QueryOptions) ([]Record, error) {
	s.mu.Lock()
	records := append([]Record(nil), s.records...)
	s.mu.Unlock()

	return filterRecords(ctx, records, options)
}

func (s *Store) Size() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.records)
}

func filterRecords(ctx context.Context, records []Record, options QueryOptions) ([]Record, error) {
	output := make([]Record, 0, len(records))
	for _, record := range records {
		if ctx != nil {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			default:
			}
		}
		if options.NPCID != "" && record.NPCID != options.NPCID {
			continue
		}
		if options.Faction != "" && record.Faction != options.Faction {
			continue
		}
		if len(options.Tags) > 0 && !containsAllTags(record.Tags, options.Tags) {
			continue
		}
		output = append(output, record)
		if options.Limit > 0 && len(output) >= options.Limit {
			break
		}
	}
	return output, nil
}

func containsAllTags(tags []string, required []string) bool {
	if len(required) == 0 {
		return true
	}
	index := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		index[strings.ToLower(tag)] = struct{}{}
	}
	for _, tag := range required {
		if _, ok := index[strings.ToLower(tag)]; !ok {
			return false
		}
	}
	return true
}

func recordFromChunk(chunk filter.ApprovedLoreChunk) Record {
	return Record{
		Text:           chunk.Text(),
		Faction:        chunk.Faction(),
		Tags:           chunk.Tags(),
		Timestamp:      chunk.Timestamp(),
		NPCID:          chunk.NPCID(),
		Shard:          chunk.Shard(),
		ContinuityHash: chunk.ContinuityHash(),
	}
}
