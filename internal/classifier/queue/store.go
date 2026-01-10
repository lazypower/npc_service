package queue

import (
	"context"
	"log"

	"npc_service/internal/classifier/filter"
)

type NoopVectorStore struct{}

func (NoopVectorStore) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error {
	_ = ctx
	log.Printf("NoopVectorStore: dropped chunk faction=%s tags=%v", chunk.Faction(), chunk.Tags())
	return nil
}
