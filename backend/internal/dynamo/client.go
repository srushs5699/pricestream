package dynamo

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/srushti/pricestream/internal/graphql/model"
)

const (
	PriceHistoryTable = "PriceHistory"
	WatchlistTable    = "Watchlist"
	SignalsTable      = "Signals"
)

type Client struct {
	db *dynamodb.Client
}

func New() (*Client, error) {
	endpoint := os.Getenv("DYNAMODB_ENDPOINT")
	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}

	var cfg aws.Config
	var err error

	if endpoint != "" {
		// LocalStack mode
		cfg, err = config.LoadDefaultConfig(context.Background(),
			config.WithRegion(region),
			config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
			config.WithEndpointResolverWithOptions(aws.EndpointResolverWithOptionsFunc(
				func(service, reg string, options ...interface{}) (aws.Endpoint, error) {
					return aws.Endpoint{URL: endpoint}, nil
				},
			)),
		)
	} else {
		cfg, err = config.LoadDefaultConfig(context.Background(), config.WithRegion(region))
	}

	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	return &Client{db: dynamodb.NewFromConfig(cfg)}, nil
}

func (c *Client) EnsureTables(ctx context.Context) error {
	tables := []struct {
		name   string
		pk     string
		sk     string
		gsiPk  string
		gsiSk  string
		gsiName string
	}{
		{PriceHistoryTable, "product_id", "timestamp", "", "", ""},
		{WatchlistTable, "user_id", "product_id", "", "", ""},
		{SignalsTable, "id", "triggered_at", "product_id", "triggered_at", "ProductIndex"},
	}

	for _, t := range tables {
		attrs := []types.AttributeDefinition{
			{AttributeName: aws.String(t.pk), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String(t.sk), AttributeType: types.ScalarAttributeTypeS},
		}
		keySchema := []types.KeySchemaElement{
			{AttributeName: aws.String(t.pk), KeyType: types.KeyTypeHash},
			{AttributeName: aws.String(t.sk), KeyType: types.KeyTypeRange},
		}

		input := &dynamodb.CreateTableInput{
			TableName:            aws.String(t.name),
			AttributeDefinitions: attrs,
			KeySchema:            keySchema,
			BillingMode:          types.BillingModePayPerRequest,
		}

		if t.gsiPk != "" {
			input.AttributeDefinitions = append(input.AttributeDefinitions,
				types.AttributeDefinition{AttributeName: aws.String(t.gsiPk), AttributeType: types.ScalarAttributeTypeS},
			)
			input.GlobalSecondaryIndexes = []types.GlobalSecondaryIndex{
				{
					IndexName: aws.String(t.gsiName),
					KeySchema: []types.KeySchemaElement{
						{AttributeName: aws.String(t.gsiPk), KeyType: types.KeyTypeHash},
						{AttributeName: aws.String(t.gsiSk), KeyType: types.KeyTypeRange},
					},
					Projection: &types.Projection{ProjectionType: types.ProjectionTypeAll},
				},
			}
		}

		_, err := c.db.CreateTable(ctx, input)
		if err != nil {
			// Ignore ResourceInUseException (table already exists)
			var resInUse *types.ResourceInUseException
			if !isErrType(err, &resInUse) {
				fmt.Printf("Warning creating table %s: %v\n", t.name, err)
			}
		}
	}
	return nil
}

func isErrType(err error, target interface{}) bool {
	return fmt.Sprintf("%T", err) == fmt.Sprintf("%T", target)
}

func (c *Client) WritePricePoint(ctx context.Context, productID, productName, category, timestamp string, price float64) error {
	item := map[string]types.AttributeValue{
		"product_id":   &types.AttributeValueMemberS{Value: productID},
		"timestamp":    &types.AttributeValueMemberS{Value: timestamp},
		"product_name": &types.AttributeValueMemberS{Value: productName},
		"category":     &types.AttributeValueMemberS{Value: category},
		"price":        &types.AttributeValueMemberN{Value: fmt.Sprintf("%.2f", price)},
	}
	_, err := c.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(PriceHistoryTable),
		Item:      item,
	})
	return err
}

func (c *Client) GetPriceHistory(ctx context.Context, productID string) ([]model.PricePoint, error) {
	out, err := c.db.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(PriceHistoryTable),
		KeyConditionExpression: aws.String("product_id = :pid"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pid": &types.AttributeValueMemberS{Value: productID},
		},
		ScanIndexForward: aws.Bool(true),
		Limit:            aws.Int32(100),
	})
	if err != nil {
		return nil, err
	}

	var points []model.PricePoint
	for _, item := range out.Items {
		var pp struct {
			Timestamp string  `dynamodbav:"timestamp"`
			Price     float64 `dynamodbav:"price"`
		}
		if err := attributevalue.UnmarshalMap(item, &pp); err == nil {
			points = append(points, model.PricePoint{Timestamp: pp.Timestamp, Price: pp.Price})
		}
	}
	return points, nil
}

func (c *Client) WriteSignal(ctx context.Context, sig model.Signal) error {
	item := map[string]types.AttributeValue{
		"id":             &types.AttributeValueMemberS{Value: sig.ID},
		"triggered_at":   &types.AttributeValueMemberS{Value: sig.TriggeredAt},
		"product_id":     &types.AttributeValueMemberS{Value: sig.ProductID},
		"product_name":   &types.AttributeValueMemberS{Value: sig.ProductName},
		"trigger_price":  &types.AttributeValueMemberN{Value: fmt.Sprintf("%.2f", sig.TriggerPrice)},
		"moving_average": &types.AttributeValueMemberN{Value: fmt.Sprintf("%.2f", sig.MovingAverage)},
		"drop_percent":   &types.AttributeValueMemberN{Value: fmt.Sprintf("%.2f", sig.DropPercent)},
	}
	_, err := c.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(SignalsTable),
		Item:      item,
	})
	return err
}

func (c *Client) GetRecentSignals(ctx context.Context, limit int) ([]model.Signal, error) {
	out, err := c.db.Scan(ctx, &dynamodb.ScanInput{
		TableName: aws.String(SignalsTable),
		Limit:     aws.Int32(int32(limit)),
	})
	if err != nil {
		return nil, err
	}

	var signals []model.Signal
	for _, item := range out.Items {
		var s struct {
			ID            string  `dynamodbav:"id"`
			ProductID     string  `dynamodbav:"product_id"`
			ProductName   string  `dynamodbav:"product_name"`
			TriggerPrice  float64 `dynamodbav:"trigger_price"`
			MovingAverage float64 `dynamodbav:"moving_average"`
			DropPercent   float64 `dynamodbav:"drop_percent"`
			TriggeredAt   string  `dynamodbav:"triggered_at"`
		}
		if err := attributevalue.UnmarshalMap(item, &s); err == nil {
			signals = append(signals, model.Signal{
				ID:            s.ID,
				ProductID:     s.ProductID,
				ProductName:   s.ProductName,
				TriggerPrice:  s.TriggerPrice,
				MovingAverage: s.MovingAverage,
				DropPercent:   s.DropPercent,
				TriggeredAt:   s.TriggeredAt,
			})
		}
	}
	return signals, nil
}

func (c *Client) AddToWatchlist(ctx context.Context, userID, productID string, threshold float64) error {
	item := map[string]types.AttributeValue{
		"user_id":    &types.AttributeValueMemberS{Value: userID},
		"product_id": &types.AttributeValueMemberS{Value: productID},
		"threshold":  &types.AttributeValueMemberN{Value: fmt.Sprintf("%.2f", threshold)},
		"added_at":   &types.AttributeValueMemberS{Value: time.Now().UTC().Format(time.RFC3339)},
	}
	_, err := c.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(WatchlistTable),
		Item:      item,
	})
	return err
}

func (c *Client) RemoveFromWatchlist(ctx context.Context, userID, productID string) error {
	_, err := c.db.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: aws.String(WatchlistTable),
		Key: map[string]types.AttributeValue{
			"user_id":    &types.AttributeValueMemberS{Value: userID},
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
	})
	return err
}

func (c *Client) GetWatchlist(ctx context.Context, userID string) ([]string, error) {
	out, err := c.db.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(WatchlistTable),
		KeyConditionExpression: aws.String("user_id = :uid"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":uid": &types.AttributeValueMemberS{Value: userID},
		},
	})
	if err != nil {
		return nil, err
	}

	var ids []string
	for _, item := range out.Items {
		if pid, ok := item["product_id"].(*types.AttributeValueMemberS); ok {
			ids = append(ids, pid.Value)
		}
	}
	return ids, nil
}
