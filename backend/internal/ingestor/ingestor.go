package ingestor

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/srushti/pricestream/internal/graphql/model"
)

const StreamName = "price-events"

type Ingestor struct {
	rdb      *redis.Client
	products []csvProduct
}

type csvProduct struct {
	id       string
	name     string
	category string
	price    float64
	movingAvg float64
}

func New(rdb *redis.Client) *Ingestor {
	return &Ingestor{rdb: rdb}
}

func (ing *Ingestor) LoadCSV(path string) error {
	f, err := os.Open(path)
	if err != nil {
		// Generate synthetic data if CSV not found
		fmt.Printf("[ingestor] CSV not found at %s, using synthetic data\n", path)
		ing.products = syntheticProducts()
		return nil
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.LazyQuotes = true
	r.FieldsPerRecord = -1

	rows, err := r.ReadAll()
	if err != nil {
		return fmt.Errorf("failed to read CSV: %w", err)
	}

	if len(rows) < 2 {
		ing.products = syntheticProducts()
		return nil
	}

	// Find column indices
	header := rows[0]
	idxName, idxPrice, idxCat := -1, -1, -1
	for i, h := range header {
		h = strings.ToLower(strings.TrimSpace(h))
		switch {
		case strings.Contains(h, "product_name") || strings.Contains(h, "name"):
			idxName = i
		case strings.Contains(h, "discounted_price") || strings.Contains(h, "price"):
			idxPrice = i
		case strings.Contains(h, "category"):
			idxCat = i
		}
	}

	seen := map[string]bool{}
	for i, row := range rows[1:] {
		if i >= 50 { // cap at 50 products for performance
			break
		}
		if len(row) <= max(idxName, idxPrice, idxCat) {
			continue
		}

		name := strings.TrimSpace(row[idxName])
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true

		priceStr := strings.TrimSpace(row[idxPrice])
		priceStr = strings.ReplaceAll(priceStr, "₹", "")
		priceStr = strings.ReplaceAll(priceStr, ",", "")
		priceStr = strings.TrimSpace(priceStr)
		price, err := strconv.ParseFloat(priceStr, 64)
		if err != nil || price <= 0 {
			price = 20 + rand.Float64()*200
		}
		// Convert INR to USD roughly
		if price > 500 {
			price = price / 83.0
		}
		price = math.Round(price*100) / 100

		cat := "General"
		if idxCat >= 0 && idxCat < len(row) {
			cat = strings.TrimSpace(row[idxCat])
			if cat == "" {
				cat = "General"
			}
			parts := strings.Split(cat, "|")
			cat = strings.TrimSpace(parts[0])
		}

		id := fmt.Sprintf("prod-%03d", len(ing.products)+1)
		ing.products = append(ing.products, csvProduct{
			id:        id,
			name:      truncate(name, 60),
			category:  cat,
			price:     price,
			movingAvg: price * (1.0 + rand.Float64()*0.1), // seed MA slightly above base
		})
	}

	if len(ing.products) == 0 {
		ing.products = syntheticProducts()
	}
	fmt.Printf("[ingestor] Loaded %d products from CSV\n", len(ing.products))
	return nil
}

func (ing *Ingestor) Run(ctx context.Context) {
	fmt.Println("[ingestor] Starting price event stream...")
	ticker := time.NewTicker(800 * time.Millisecond)
	defer ticker.Stop()

	// Local moving average tracker
	mavg := make(map[string]float64)
	for _, p := range ing.products {
		mavg[p.id] = p.movingAvg
	}

	prices := make(map[string]float64)
	for _, p := range ing.products {
		prices[p.id] = p.price
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Pick a random product and simulate a price change
			p := ing.products[rand.Intn(len(ing.products))]
			prev := prices[p.id]

			// Simulate: 70% small drift, 20% moderate drop, 10% spike drop (buy signal)
			var newPrice float64
			r := rand.Float64()
			switch {
			case r < 0.70:
				newPrice = prev * (1 + (rand.Float64()-0.5)*0.02) // ±1% drift
			case r < 0.90:
				newPrice = prev * (1 - rand.Float64()*0.04) // up to -4% drop
			default:
				newPrice = prev * (1 - 0.05 - rand.Float64()*0.05) // -5% to -10% spike
			}
			newPrice = math.Max(1.0, math.Round(newPrice*100)/100)
			prices[p.id] = newPrice

			// Update exponential moving average (alpha=0.1)
			mavg[p.id] = mavg[p.id]*0.9 + newPrice*0.1

			event := model.PriceEvent{
				ProductID:   p.id,
				ProductName: p.name,
				Category:    p.category,
				Price:       newPrice,
				PrevPrice:   prev,
				MovingAvg:   math.Round(mavg[p.id]*100) / 100,
				Timestamp:   time.Now().UTC().Format(time.RFC3339Nano),
			}

			payload, _ := json.Marshal(event)
			err := ing.rdb.XAdd(ctx, &redis.XAddArgs{
				Stream: StreamName,
				MaxLen: 10000,
				Approx: true,
				Values: map[string]interface{}{"data": string(payload)},
			}).Err()
			if err != nil && ctx.Err() == nil {
				fmt.Printf("[ingestor] Redis XAdd error: %v\n", err)
			}
		}
	}
}

func syntheticProducts() []csvProduct {
	products := []struct{ name, cat string }{
		{"Sony WH-1000XM5 Headphones", "Electronics"},
		{"Apple AirPods Pro (2nd Gen)", "Electronics"},
		{"Samsung 65\" QLED 4K TV", "Electronics"},
		{"Instant Pot Duo 7-in-1", "Kitchen"},
		{"Dyson V15 Detect Vacuum", "Home"},
		{"Kindle Paperwhite", "Electronics"},
		{"Nike Air Max 270", "Footwear"},
		{"Levi's 501 Original Jeans", "Clothing"},
		{"The North Face Thermoball Jacket", "Clothing"},
		{"LEGO Star Wars Millennium Falcon", "Toys"},
		{"Vitamix 5200 Blender", "Kitchen"},
		{"Ninja Foodi Air Fryer", "Kitchen"},
		{"Bose SoundLink Revolve+", "Electronics"},
		{"Fitbit Charge 6", "Wearables"},
		{"Anker PowerCore 26800mAh", "Electronics"},
		{"Patagonia Better Sweater Fleece", "Clothing"},
		{"Hydro Flask 32oz Water Bottle", "Outdoors"},
		{"Cuisinart 14-Cup Food Processor", "Kitchen"},
		{"iRobot Roomba j7+", "Home"},
		{"GoPro HERO12 Black", "Electronics"},
	}
	var out []csvProduct
	for i, p := range products {
		price := 30.0 + rand.Float64()*470
		price = math.Round(price*100) / 100
		out = append(out, csvProduct{
			id:        fmt.Sprintf("prod-%03d", i+1),
			name:      p.name,
			category:  p.cat,
			price:     price,
			movingAvg: price * (1.0 + 0.03 + rand.Float64()*0.08),
		})
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}

func max(a, b, c int) int {
	m := a
	if b > m {
		m = b
	}
	if c > m {
		m = c
	}
	return m
}
