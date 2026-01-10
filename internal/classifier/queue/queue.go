package queue

import (
	"context"
	"errors"
	"log"
	"time"

	"npc_service/internal/classifier"
	"npc_service/internal/classifier/filter"
	"npc_service/internal/context/hysteresis"
)

const (
	postClassifierTimeout = 500 * time.Millisecond
)

var ErrQueueFull = errors.New("post-classifier queue full")

type VectorStore interface {
	Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error
}

type PostClassifier interface {
	Classify(ctx context.Context, window hysteresis.Window3, npcReply string) (classifier.PostClassification, error)
}

type PostQueue struct {
	jobs       chan PostClassificationJob
	classifier PostClassifier
	store      VectorStore
}

func New(size int, classifier PostClassifier, store VectorStore) *PostQueue {
	return &PostQueue{
		jobs:       make(chan PostClassificationJob, size),
		classifier: classifier,
		store:      store,
	}
}

func (q *PostQueue) Start() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("Post-classifier worker panic (recovered): %v", r)
			}
		}()

		for job := range q.jobs {
			q.handleJob(job)
		}
	}()
}

func (q *PostQueue) Enqueue(job PostClassificationJob) error {
	select {
	case q.jobs <- job:
		return nil
	default:
		return ErrQueueFull
	}
}

func (q *PostQueue) handleJob(job PostClassificationJob) {
	if q.classifier == nil {
		log.Printf("Post-classifier queue: classifier not configured")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), postClassifierTimeout)
	defer cancel()

	result, err := q.classifier.Classify(ctx, job.Window, job.NPCReply)
	if err != nil {
		log.Printf("Post-classifier error session=%s npc=%s: %v", job.SessionID, job.Persona.ID, err)
		return
	}

	continuityHash := classifier.HashWindow(job.Window.Turns[:])
	faction := "global"
	if value, ok := job.Persona.Frontmatter["faction"].(string); ok && value != "" {
		faction = value
	}

	input := filter.FilterInput{
		Text:           job.NPCReply,
		Faction:        faction,
		NPCID:          job.Persona.ID,
		Shard:          faction,
		ContinuityHash: continuityHash,
		Timestamp:      time.Now(),
		Classification: result,
	}

	chunk, ok, err := filter.FilterForRAG(input)
	if err != nil {
		log.Printf("FilterForRAG error session=%s npc=%s: %v", job.SessionID, job.Persona.ID, err)
		return
	}
	if !ok {
		return
	}

	if q.store == nil {
		log.Printf("Post-classifier queue: no vector store configured")
		return
	}

	if err := q.store.Insert(ctx, chunk); err != nil {
		log.Printf("Vector store insert failed session=%s npc=%s: %v", job.SessionID, job.Persona.ID, err)
	}
}
