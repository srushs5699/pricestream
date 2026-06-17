package model

type SignalType string

const (
	SignalTypeBuy     SignalType = "BUY"
	SignalTypeWatch   SignalType = "WATCH"
	SignalTypeNeutral SignalType = "NEUTRAL"
)

type Product struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	Category           string     `json:"category"`
	CurrentPrice       float64    `json:"currentPrice"`
	OriginalPrice      float64    `json:"originalPrice"`
	PriceChange        float64    `json:"priceChange"`
	PriceChangePercent float64    `json:"priceChangePercent"`
	MovingAverage      float64    `json:"movingAverage"`
	Signal             SignalType `json:"signal"`
	LastUpdated        string     `json:"lastUpdated"`
}

type PricePoint struct {
	Timestamp string  `json:"timestamp"`
	Price     float64 `json:"price"`
}

type Signal struct {
	ID           string  `json:"id"`
	ProductID    string  `json:"productId"`
	ProductName  string  `json:"productName"`
	TriggerPrice float64 `json:"triggerPrice"`
	MovingAverage float64 `json:"movingAverage"`
	DropPercent  float64 `json:"dropPercent"`
	TriggeredAt  string  `json:"triggeredAt"`
}

type WatchlistItem struct {
	ProductID string  `json:"productId"`
	UserID    string  `json:"userId"`
	Threshold float64 `json:"threshold"`
	AddedAt   string  `json:"addedAt"`
}

type PriceEvent struct {
	ProductID    string  `json:"product_id"`
	ProductName  string  `json:"product_name"`
	Category     string  `json:"category"`
	Price        float64 `json:"price"`
	PrevPrice    float64 `json:"prev_price"`
	MovingAvg    float64 `json:"moving_avg"`
	Timestamp    string  `json:"timestamp"`
}
