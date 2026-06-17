package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/srushti/pricestream/internal/dynamo"
	"github.com/srushti/pricestream/internal/graphql/model"
	"github.com/srushti/pricestream/internal/graphql/store"
	"github.com/srushti/pricestream/internal/ingestor"
)

type Consumer struct {
	rdb    *redis.Client
	db     *dynamo.Client
	store  *store.Store
	lastID string
}

func New(rdb *redis.Client, db *dynamo.Client, st *store.Store) *Consumer {
	return &Consumer{
		rdb:    rdb,
		db:     db,
		store:  st,
		lastID: "$",
	}
}

func (c *Consumer) Run(ctx context.Context) {
	fmt.Println("[consumer] Starting Redis Streams consumer...")
	// Start from beginning on first run to catch any events published before we start reading
	c.lastID = "0"

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		streams, err := c.rdb.XRead(ctx, &redis.XReadArgs{
			Streams: []string{ingestor.StreamName, c.lastID},
			Count:   20,
			Block:   500 * time.Millisecond,
		}).Result()

		if err != nil {
			if err == redis.Nil || err == context.DeadlineExceeded {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			fmt.Printf("[consumer] XRead error: %v\n", err)
			time.Sleep(time.Second)
			continue
		}

		for _, stream := range streams {
			for _, msg := range stream.Messages {
				c.lastID = msg.ID
				c.processMessage(ctx, msg)
			}
		}
	}
}

func (c *Consumer) processMessage(ctx context.Context, msg redis.XMessage) {
	raw, ok := msg.Values["data"].(string)
	if !ok {
		return
	}

	var event model.PriceEvent
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		fmt.Printf("[consumer] Failed to unmarshal event: %v\n", err)
		return
	}

	// Apply to in-memory store and check if signal fired
	product, signalFired := c.store.ApplyPriceEvent(event)

	// Broadcast price update to GraphQL subscribers
	select {
	case c.store.PriceUpdates <- product:
	default:
		// drop if no subscriber is keeping up
	}

	// Write to DynamoDB (non-blocking, best-effort)
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := c.db.WritePricePoint(bgCtx, event.ProductID, event.ProductName, event.Category, event.Timestamp, event.Price); err != nil {
			fmt.Printf("[consumer] DynamoDB write error: %v\n", err)
		}
	}()

	if signalFired {
		dropPct := (event.MovingAvg - event.Price) / event.MovingAvg * 100
		sig := model.Signal{
			ID:            uuid.New().String(),
			ProductID:     event.ProductID,
			ProductName:   event.ProductName,
			TriggerPrice:  event.Price,
			MovingAverage: event.MovingAvg,
			DropPercent:   dropPct,
			TriggeredAt:   event.Timestamp,
		}

		c.store.AddSignal(sig)

		select {
		case c.store.SignalFired <- sig:
		default:
		}

		// Persist signal to DynamoDB
		go func(s model.Signal) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := c.db.WriteSignal(bgCtx, s); err != nil {
				fmt.Printf("[consumer] DynamoDB signal write error: %v\n", err)
			}
		}(sig)

		fmt.Printf("[consumer] BUY SIGNAL: %s @ $%.2f (%.1f%% below MA $%.2f)\n",
			event.ProductName, event.Price, dropPct, event.MovingAvg)
	}
}
