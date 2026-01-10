package filter

import "time"

type ApprovedLoreChunk struct {
	text           string
	faction        string
	timestamp      time.Time
	tags           []string
	npcID          string
	shard          string
	continuityHash string
}

func newApprovedLoreChunk(text, faction, npcID, shard, continuityHash string, timestamp time.Time, tags []string) ApprovedLoreChunk {
	return ApprovedLoreChunk{
		text:           text,
		faction:        faction,
		timestamp:      timestamp,
		tags:           append([]string(nil), tags...),
		npcID:          npcID,
		shard:          shard,
		continuityHash: continuityHash,
	}
}

func (c ApprovedLoreChunk) Text() string {
	return c.text
}

func (c ApprovedLoreChunk) Faction() string {
	return c.faction
}

func (c ApprovedLoreChunk) Timestamp() time.Time {
	return c.timestamp
}

func (c ApprovedLoreChunk) Tags() []string {
	return append([]string(nil), c.tags...)
}

func (c ApprovedLoreChunk) NPCID() string {
	return c.npcID
}

func (c ApprovedLoreChunk) Shard() string {
	return c.shard
}

func (c ApprovedLoreChunk) ContinuityHash() string {
	return c.continuityHash
}
