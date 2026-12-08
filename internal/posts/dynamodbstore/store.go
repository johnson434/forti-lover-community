package dynamodbstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/johnson434/forti-lover-community/internal/posts"
)

type Store struct {
	client *dynamodb.Client
	table  string
}

func New(ctx context.Context, table, endpoint string) (*Store, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load AWS configuration: %w", err)
	}
	if cfg.Region == "" {
		return nil, errors.New("AWS region is required")
	}
	client := dynamodb.NewFromConfig(cfg, func(options *dynamodb.Options) {
		if endpoint != "" {
			options.BaseEndpoint = &endpoint
		}
	})
	return &Store{client: client, table: table}, nil
}

func (s *Store) List(ctx context.Context, solution string) ([]posts.Post, error) {
	keyCondition := "#solution = :solution"
	consistent := true
	paginator := dynamodb.NewQueryPaginator(s.client, &dynamodb.QueryInput{
		ConsistentRead:            &consistent,
		TableName:                 &s.table,
		KeyConditionExpression:    &keyCondition,
		ExpressionAttributeNames:  map[string]string{"#solution": "solution"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":solution": &types.AttributeValueMemberS{Value: solution}},
	})
	var result []posts.Post
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		var entries []posts.Post
		if err := attributevalue.UnmarshalListOfMaps(page.Items, &entries); err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !entry.Deleted {
				result = append(result, entry)
			}
		}
	}
	return result, nil
}

func (s *Store) Get(ctx context.Context, solution, slug string) (posts.Post, bool, error) {
	consistent := true
	item, err := s.client.GetItem(ctx, &dynamodb.GetItemInput{
		ConsistentRead: &consistent,
		TableName:      &s.table,
		Key: map[string]types.AttributeValue{
			"solution": &types.AttributeValueMemberS{Value: solution},
			"slug":     &types.AttributeValueMemberS{Value: slug},
		},
	})
	if err != nil || len(item.Item) == 0 {
		return posts.Post{}, false, err
	}
	var post posts.Post
	err = attributevalue.UnmarshalMap(item.Item, &post)
	return post, err == nil && !post.Deleted, err
}
