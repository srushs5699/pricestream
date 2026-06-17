package graphql

import (
	"context"
	"fmt"
	"time"

	"github.com/srushti/pricestream/internal/dynamo"
	"github.com/srushti/pricestream/internal/graphql/model"
	"github.com/srushti/pricestream/internal/graphql/store"
)

type Resolver struct {
	Store *store.Store
	DB    *dynamo.Client
}

// ---- Query resolvers ----

func (r *Resolver) QueryProducts(ctx context.Context) ([]*model.Product, error) {
	products := r.Store.GetAllProducts()
	result := make([]*model.Product, len(products))
	for i := range products {
		p := products[i]
		result[i] = &p
	}
	return result, nil
}

func (r *Resolver) QueryProduct(ctx context.Context, id string) (*model.Product, error) {
	p, ok := r.Store.GetProduct(id)
	if !ok {
		return nil, fmt.Errorf("product %s not found", id)
	}
	return p, nil
}

func (r *Resolver) QueryPriceHistory(ctx context.Context, productID string) ([]*model.PricePoint, error) {
	points := r.Store.GetPriceHistory(productID)
	result := make([]*model.PricePoint, len(points))
	for i := range points {
		pp := points[i]
		result[i] = &pp
	}
	return result, nil
}

func (r *Resolver) QuerySignals(ctx context.Context, limit *int) ([]*model.Signal, error) {
	n := 20
	if limit != nil {
		n = *limit
	}
	sigs := r.Store.GetSignals(n)
	result := make([]*model.Signal, len(sigs))
	for i := range sigs {
		s := sigs[i]
		result[i] = &s
	}
	return result, nil
}

func (r *Resolver) QueryWatchlist(ctx context.Context, userID string) ([]*model.Product, error) {
	ids, err := r.DB.GetWatchlist(ctx, userID)
	if err != nil {
		return nil, err
	}
	var result []*model.Product
	for _, id := range ids {
		if p, ok := r.Store.GetProduct(id); ok {
			result = append(result, p)
		}
	}
	return result, nil
}

// ---- Mutation resolvers ----

func (r *Resolver) MutationAddToWatchlist(ctx context.Context, userID, productID string, threshold float64) (*model.WatchlistItem, error) {
	if err := r.DB.AddToWatchlist(ctx, userID, productID, threshold); err != nil {
		return nil, err
	}
	return &model.WatchlistItem{
		ProductID: productID,
		UserID:    userID,
		Threshold: threshold,
		AddedAt:   time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (r *Resolver) MutationRemoveFromWatchlist(ctx context.Context, userID, productID string) (bool, error) {
	if err := r.DB.RemoveFromWatchlist(ctx, userID, productID); err != nil {
		return false, err
	}
	return true, nil
}

// ---- Subscription resolvers ----

func (r *Resolver) SubscribePriceUpdated(ctx context.Context) (<-chan *model.Product, error) {
	ch := make(chan *model.Product, 16)

	go func() {
		defer close(ch)
		for {
			select {
			case <-ctx.Done():
				return
			case p := <-r.Store.PriceUpdates:
				product := p
				select {
				case ch <- &product:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return ch, nil
}

func (r *Resolver) SubscribeSignalFired(ctx context.Context) (<-chan *model.Signal, error) {
	ch := make(chan *model.Signal, 8)

	go func() {
		defer close(ch)
		for {
			select {
			case <-ctx.Done():
				return
			case s := <-r.Store.SignalFired:
				sig := s
				select {
				case ch <- &sig:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return ch, nil
}
