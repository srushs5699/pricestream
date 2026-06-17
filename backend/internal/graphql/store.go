package store

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sync"
	"time"

	"github.com/srushti/pricestream/internal/graphql/model"
)

// SeedEntry represents a row from the PySpark-generated seed file
type SeedEntry struct {
	ProductID     string  `json:"product_id"`
	ProductName   string  `json:"product_name"`
	Category      string  `json:"category"`
	BasePrice     float64 `json:"base_price"`
	MovingAverage float64 `json:"moving_avg"`
}

type ProductState struct {
	model.Product
	PriceHistory []model.PricePoint
}

type Store struct {
	mu       sync.RWMutex
	products map[string]*ProductState
	signals  []model.Signal

	PriceUpdates chan model.Product
	SignalFired  chan model.Signal
}

func New() *Store {
	return &Store{
		products:     make(map[string]*ProductState),
		PriceUpdates: make(chan model.Product, 256),
		SignalFired:  make(chan model.Signal, 64),
	}
}

func (s *Store) LoadSeed(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("seed file not found at %s: %w", path, err)
	}

	var entries []SeedEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("failed to parse seed: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range entries {
		s.products[e.ProductID] = &ProductState{
			Product: model.Product{
				ID:            e.ProductID,
				Name:          e.ProductName,
				Category:      e.Category,
				CurrentPrice:  e.BasePrice,
				OriginalPrice: e.BasePrice,
				MovingAverage: e.MovingAverage,
				Signal:        model.SignalTypeNeutral,
				LastUpdated:   time.Now().UTC().Format(time.RFC3339),
			},
		}
	}
	fmt.Printf("[store] Loaded %d products from seed\n", len(entries))
	return nil
}

func (s *Store) ApplyPriceEvent(event model.PriceEvent) (model.Product, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ps, ok := s.products[event.ProductID]
	if !ok {
		// Auto-create if missing
		ps = &ProductState{
			Product: model.Product{
				ID:            event.ProductID,
				Name:          event.ProductName,
				Category:      event.Category,
				OriginalPrice: event.Price,
				MovingAverage: event.MovingAvg,
			},
		}
		s.products[event.ProductID] = ps
	}

	prev := ps.CurrentPrice
	ps.CurrentPrice = event.Price
	ps.MovingAverage = event.MovingAvg
	ps.LastUpdated = event.Timestamp
	ps.PriceChange = event.Price - prev
	if prev > 0 {
		ps.PriceChangePercent = (ps.PriceChange / prev) * 100
	}

	// Signal logic: BUY if price drops >5% below moving average
	dropFromAvg := (event.MovingAvg - event.Price) / event.MovingAvg * 100
	fired := false
	if dropFromAvg >= 5.0 {
		ps.Signal = model.SignalTypeBuy
		fired = true
	} else if dropFromAvg >= 2.0 {
		ps.Signal = model.SignalTypeWatch
	} else {
		ps.Signal = model.SignalTypeNeutral
	}

	// Append to history (cap at 50 points)
	ps.PriceHistory = append(ps.PriceHistory, model.PricePoint{
		Timestamp: event.Timestamp,
		Price:     math.Round(event.Price*100) / 100,
	})
	if len(ps.PriceHistory) > 50 {
		ps.PriceHistory = ps.PriceHistory[len(ps.PriceHistory)-50:]
	}

	return ps.Product, fired
}

func (s *Store) GetAllProducts() []model.Product {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Product, 0, len(s.products))
	for _, ps := range s.products {
		out = append(out, ps.Product)
	}
	return out
}

func (s *Store) GetProduct(id string) (*model.Product, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ps, ok := s.products[id]
	if !ok {
		return nil, false
	}
	p := ps.Product
	return &p, true
}

func (s *Store) GetPriceHistory(productID string) []model.PricePoint {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ps, ok := s.products[productID]
	if !ok {
		return nil
	}
	cp := make([]model.PricePoint, len(ps.PriceHistory))
	copy(cp, ps.PriceHistory)
	return cp
}

func (s *Store) AddSignal(sig model.Signal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signals = append([]model.Signal{sig}, s.signals...)
	if len(s.signals) > 100 {
		s.signals = s.signals[:100]
	}
}

func (s *Store) GetSignals(limit int) []model.Signal {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > len(s.signals) {
		limit = len(s.signals)
	}
	return s.signals[:limit]
}
